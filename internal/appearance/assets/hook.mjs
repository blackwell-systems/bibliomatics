// bibliomatics appearances: one layout, several printed appearances.
//
// Preloaded into a supported Vivliostyle CLI process by `bibliomatics
// appearances render` with
//   BIBLIOMATICS_APPEARANCES_SPEC=spec.json node --import hook.mjs cli.js build ...
// loader.mjs routes the CLI's print call, its post-processing call and the
// start of its layout wait through the globals below, so the CLI keeps doing
// everything else (server, viewer, waits, metadata, outline, page boxes).
//
// When the CLI prints the laid-out publication, this hook fingerprints the
// laid-out geometry (every element box, text run box and image natural size,
// relative to its page, under print media), prints the primary appearance
// exactly as the CLI would and then, for each derived appearance, applies its
// paint-only transform to the laid-out DOM, checks that no primary-only color
// remains and every theme image loaded, fingerprints again and prints only if
// the geometry is unchanged. The undo log then restores the primary DOM. The
// CLI's own post-processing runs once per printed buffer. An appearance that
// fails a check is refused (recorded, no output); the caller renders it
// separately. Any error in restoring the primary geometry fails the render.
//
// Generated from the PL4 research hook (examples/pagination/geometry_hook.mjs)
// without its research-only instruments.
import { register } from "node:module";
import crypto from "node:crypto";
import fs from "node:fs";
import { performance } from "node:perf_hooks";

const spec = JSON.parse(fs.readFileSync(process.env.BIBLIOMATICS_APPEARANCES_SPEC, "utf8"));
register("./loader.mjs", import.meta.url, { data: { chunk: spec.chunk, sha256: spec.sha256 } });

const report = { schema_version: 1, derived: [], events: [] };
const buffers = new Map();
const PAGES = "#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]";

function save() {
  fs.writeFileSync(spec.report, JSON.stringify(report, null, 2) + "\n");
}

async function timed(name, fn) {
  const start = performance.now();
  try {
    return await fn();
  } finally {
    report.events.push({ name, start_ms: start, ms: performance.now() - start });
  }
}


// ---- Functions evaluated in the viewer page (self-contained). ----

function fingerprint(selector) {
  // Boxes are relative to their page container, so where the viewer places
  // the page does not matter. Adjacent text nodes are measured as one run,
  // because serializing and parsing a document merges them.
  const pages = [...document.querySelectorAll(selector)];
  const parts = [];
  const r = (v) => Math.round(v * 64);
  const range = document.createRange();
  let elements = 0, texts = 0, empty = 0, images = 0;
  pages.forEach((page, index) => {
    const box = page.getBoundingClientRect();
    if (!box.width || !box.height) empty++;
    const rect = (b) => `${r(b.x - box.x)} ${r(b.y - box.y)} ${r(b.width)} ${r(b.height)}`;
    const walker = document.createTreeWalker(page, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
    for (let node = page; node; node = walker.nextNode()) {
      if (node.nodeType === Node.ELEMENT_NODE) {
        parts.push(`E${node.localName} ${rect(node.getBoundingClientRect())}`);
        elements++;
        if (node.localName === "img") {
          parts.push(`I${node.naturalWidth}x${node.naturalHeight} ${node.complete}`);
          images++;
        }
        continue;
      }
      if (node.previousSibling && node.previousSibling.nodeType === Node.TEXT_NODE) continue;
      let last = node, text = node.nodeValue;
      while (last.nextSibling && last.nextSibling.nodeType === Node.TEXT_NODE) {
        last = last.nextSibling;
        text += last.nodeValue;
      }
      if (!text.trim()) continue;
      range.setStart(node, 0);
      range.setEnd(last, last.nodeValue.length);
      for (const b of range.getClientRects()) parts.push(`T${rect(b)}`);
      parts.push(`X${text}`);
      texts++;
    }
    parts.push(`P${index}`);
  });
  // Hashed on the Node side, so the page needs no secure context.
  return {
    pages: pages.length, elements, texts, images, empty_pages: empty, text: parts.join("\n"),
    all_page_containers: document.querySelectorAll("[data-vivliostyle-page-container]").length,
  };
}
async function transform({ selector, paint, palette, pageSet, images, residue }) {
  const PAINT = new RegExp(paint);
  const probe = document.createElement("span");
  const norm = (v) => { probe.style.color = ""; probe.style.color = v; return probe.style.color || v; };
  const map = new Map(palette.map(([from, to]) => [norm(from), norm(to)]));
  const undo = window.__pl4Undo = [];
  const counts = { mapped: {}, set: {}, images: 0, unmapped: {} };
  const add = (m, k) => { m[k] = (m[k] || 0) + 1; };
  const pages = [...document.querySelectorAll(selector)];
  for (const page of pages) {
    for (const el of [page, ...page.querySelectorAll("*")]) {
      for (const p of [...el.style]) {
        if (!PAINT.test(p)) continue;
        const value = el.style.getPropertyValue(p);
        const to = map.get(norm(value));
        if (to === undefined) { add(counts.unmapped, `${p}: ${value}`); continue; }
        const priority = el.style.getPropertyPriority(p);
        undo.push(["style", el, p, value, priority]);
        el.style.setProperty(p, to, priority);
        add(counts.mapped, `${p}: ${value} -> ${to}`);
      }
    }
    for (const { target, property, value } of pageSet) {
      for (const el of page.matches(target) ? [page] : page.querySelectorAll(target)) {
        undo.push(["style", el, property, el.style.getPropertyValue(property), el.style.getPropertyPriority(property)]);
        if (value === null) el.style.removeProperty(property); else el.style.setProperty(property, value);
        add(counts.set, `${target} ${property}: ${value}`);
      }
    }
  }
  const loads = [];
  // Map keys are publication-relative paths: match the longest path suffix.
  const keys = Object.keys(images).sort((a, b) => b.length - a.length);
  for (const img of document.querySelectorAll(`${selector} img`)) {
    const url = new URL(img.getAttribute("src"), document.baseURI);
    const key = keys.find((k) => url.pathname.endsWith("/" + k));
    if (key === undefined) continue;
    // A replacement with a scheme (a data URL) is used as is; otherwise it is
    // a path relative to the primary image's directory.
    let next;
    if (/^[a-z][a-z0-9+.-]*:/i.test(images[key])) {
      next = new URL(images[key]);
    } else {
      next = new URL(url.href);
      next.pathname = url.pathname.slice(0, -key.length) + images[key];
    }
    undo.push(["src", img, img.getAttribute("src")]);
    img.setAttribute("src", next.href);
    loads.push(img.decode().then(() => null, (e) => `${next.href}: ${e}`));
    counts.images++;
  }
  counts.image_errors = (await Promise.all(loads)).filter(Boolean);
  // Primary-only paint that survives the transform means a slot was missed.
  // Only the bleed box and its contents are the printed page; the page
  // container's white background comes from the viewer stylesheet.
  const left = {};
  const bad = new Set(residue.map(norm));
  for (const page of pages) {
    for (const el of page.querySelectorAll("[data-vivliostyle-bleed-box], [data-vivliostyle-bleed-box] *")) {
      const cs = getComputedStyle(el);
      const svg = el instanceof SVGElement;
      for (const [p, v] of [["color", cs.color], ["background-color", cs.backgroundColor],
                            ["border-top-color", cs.borderTopStyle === "none" ? "" : cs.borderTopColor],
                            ["fill", svg ? cs.fill : ""], ["stroke", svg ? cs.stroke : ""]]) {
        if (bad.has(v)) add(left, `${p}: ${v}`);
      }
    }
  }
  counts.residue = left;
  return counts;
}

async function restore() {
  const undo = window.__pl4Undo || [];
  const loads = [];
  for (const entry of undo.reverse()) {
    if (entry[0] === "style") {
      const [, el, p, value, priority] = entry;
      if (value === "") el.style.removeProperty(p); else el.style.setProperty(p, value, priority);
    } else {
      const [, img, src] = entry;
      img.setAttribute("src", src);
      loads.push(img.decode().catch(() => null));
    }
  }
  await Promise.all(loads);
  window.__pl4Undo = [];
  return undo.length;
}

// ---- Node side. ----

async function printGeometry(page, label, keep) {
  // Pages may be hidden on screen; measure geometry as printed.
  await page.emulateMediaType("print");
  try {
    return await timed(`fingerprint:${label}`, async () => {
      const { text, ...facts } = await page.evaluate(fingerprint, PAGES);
      if (keep) fs.writeFileSync(keep, text);
      return { ...facts, bytes: text.length, sha256: crypto.createHash("sha256").update(text).digest("hex") };
    });
  } finally {
    await page.emulateMediaType(null);
  }
}
// Extra print lanes: further tabs that lay the same publication out in the
// same browser, from the same server and URL (so destination names match),
// started when the CLI starts waiting for its own layout. A lane prints only
// if its fingerprint equals the primary layout's.
const lanes = [];
globalThis.__pl4Layout = (page, browser) => {
  for (let k = 1; k < (spec.lanes || 1); k++) {
    const started = performance.now();
    lanes.push((async () => {
      const tab = await browser.newPage();
      tab.setDefaultTimeout(0);
      await tab.setViewport({ width: 800, height: 600 });
      await tab.goto(page.url(), { timeout: 0 });
      await tab.waitForFunction(() => window.coreViewer && window.coreViewer.readyState === "complete",
        { polling: 1000, timeout: 0 });
      return { tab, ready_ms: performance.now() - started };
    })().catch((error) => ({ error: String(error) })));
  }
};

async function printLane(tab, label, items, base, options) {
  for (const { derived, record } of items) {
    record.lane = label;
    try {
      record.transform = await timed(`transform:${derived.theme}`, () => tab.evaluate(transform, {
        selector: PAGES, paint: spec.paint, ...derived.transform }));
      const problems = [];
      if (Object.keys(record.transform.residue).length) problems.push("primary-only paint remains");
      if (record.transform.image_errors.length) problems.push("theme image failed to load");
      if (derived.transform.require_mapped && !Object.keys(record.transform.mapped).length) {
        problems.push("no inline paint was mapped");
      }
      if (derived.transform.image_count !== undefined && record.transform.images !== derived.transform.image_count) {
        problems.push(`replaced ${record.transform.images} of ${derived.transform.image_count} theme images`);
      }
      record.geometry = await printGeometry(tab, derived.theme);
      if (record.geometry.sha256 !== base.sha256) problems.push("geometry changed");
      if (problems.length) {
        record.refused = problems;
      } else {
        buffers.set(derived.theme, await timed(`print:${derived.theme}`, () => tab.pdf(options)));
        record.printed = true;
      }
    } catch (error) {
      record.refused = [`transform failed: ${error.message}`];
    }
    record.restored = await timed(`restore:${derived.theme}`, () => tab.evaluate(restore));
    if (!spec.production) {
      record.restored_geometry = await printGeometry(tab, `restored-${derived.theme}`);
      if (record.restored_geometry.sha256 !== base.sha256) {
        throw new Error(`appearances: restoring the primary appearance after ${derived.theme} changed the geometry`);
      }
    }
  }
  if (spec.production && items.length) {
    // One check per lane: the undo log restored the laid-out geometry.
    const restored = await printGeometry(tab, `restored-${label}`);
    if (restored.sha256 !== base.sha256) throw new Error(`appearances: lane ${label} did not restore the geometry`);
  }
}

globalThis.__pl4Pdf = async (page, cliOptions) => {
  // Draft only: an untagged print has no structure tree.
  const options = spec.untagged ? { ...cliOptions, tagged: false } : cliOptions;
  report.untagged_draft = Boolean(spec.untagged);
  report.pdf_called_ms = performance.now();
  report.pdf_options = options;
  try {
    const base = spec.fingerprint ? await printGeometry(page, "primary") : null;
    report.primary = { geometry: base };
    // An empty or unmeasured fingerprint would make every comparison pass.
    const vacuous = base && (!base.pages || base.empty_pages || !base.texts || !base.elements
      || base.pages !== base.all_page_containers);
    if (vacuous) report.primary.vacuous = true;
    const items = spec.derived.map((derived) => {
      const record = { theme: derived.theme, output: derived.output, printed: false };
      report.derived.push(record);
      if (!base || vacuous) record.refused = ["no usable geometry fingerprint of the primary layout"];
      return { derived, record };
    }).filter(({ record }) => !record.refused);
    // Lanes that laid out exactly the same geometry share the derived prints;
    // the deliberate probe always runs in the primary tab.
    const usable = [];
    report.lanes = [];
    for (const [i, pending] of lanes.entries()) {
      const lane = await timed(`lane-wait:${i + 1}`, () => pending);
      const record = { lane: i + 1, ready_ms: lane.ready_ms, error: lane.error };
      report.lanes.push(record);
      if (lane.error || !base || vacuous) continue;
      record.geometry = await printGeometry(lane.tab, `lane-${i + 1}`);
      record.equal = record.geometry.sha256 === base.sha256;
      if (record.equal) usable.push({ tab: lane.tab, label: `lane-${i + 1}` });
    }
    const assigned = [{ tab: page, label: "primary", items: [] }, ...usable.map((u) => ({ ...u, items: [] }))];
    const themes = items.filter(({ derived }) => !derived.theme.startsWith("probe-"));
    themes.forEach((item, i) => assigned[(i + 1) % assigned.length].items.push(item));
    assigned[0].items.push(...items.filter(({ derived }) => derived.theme.startsWith("probe-")));
    const primaryLane = async () => {
      const primary = await timed("print:primary", () => page.pdf(options));
      if (spec.fingerprint && !spec.production) {
        report.primary.after_print = await printGeometry(page, "after-primary-print");
      }
      await printLane(page, "primary", assigned[0].items, base, options);
      return primary;
    };
    const [primary] = await Promise.all([
      primaryLane(), ...assigned.slice(1).map((a) => printLane(a.tab, a.label, a.items, base, options))]);
    for (const lane of usable) await lane.tab.close();
    return primary;
  } finally {
    save();
  }
};

globalThis.__pl4PostProcess = async (postProcessPDF, args) => {
  try {
    await timed("postprocess:primary", () => postProcessPDF(args));
    for (const record of report.derived) {
      if (!record.printed) continue;
      await timed(`postprocess:${record.theme}`,
        () => postProcessPDF({ ...args, pdf: buffers.get(record.theme), output: record.output }));
      record.written = true;
    }
  } finally {
    save();
  }
};
