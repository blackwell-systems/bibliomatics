package driver

import "encoding/json"

// Scripts evaluated in the viewer page. They are bibliomatics code and use
// only the DOM the viewer produced.

// callScript returns an expression that calls a function with one JSON argument.
func callScript(fn string, arg any) string {
	b, err := json.Marshal(arg)
	if err != nil {
		panic(err)
	}
	return "(" + fn + ")(" + string(b) + ")"
}

// fingerprintScript measures every element box, text run box and image
// natural size relative to its page container. Adjacent text nodes are
// measured as one run.
const fingerprintScript = `(function (selector) {
  const pages = [...document.querySelectorAll(selector)];
  const parts = [];
  const r = (v) => Math.round(v * 64);
  const range = document.createRange();
  let elements = 0, texts = 0, empty = 0, images = 0;
  pages.forEach((page, index) => {
    const box = page.getBoundingClientRect();
    if (!box.width || !box.height) empty++;
    const rect = (b) => r(b.x - box.x) + " " + r(b.y - box.y) + " " + r(b.width) + " " + r(b.height);
    const walker = document.createTreeWalker(page, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
    for (let node = page; node; node = walker.nextNode()) {
      if (node.nodeType === Node.ELEMENT_NODE) {
        parts.push("E" + node.localName + " " + rect(node.getBoundingClientRect()));
        elements++;
        if (node.localName === "img") {
          parts.push("I" + node.naturalWidth + "x" + node.naturalHeight + " " + node.complete);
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
      for (const b of range.getClientRects()) parts.push("T" + rect(b));
      parts.push("X" + text);
      texts++;
    }
    parts.push("P" + index);
  });
  return { pages: pages.length, elements, texts, images, empty_pages: empty, text: parts.join("\n"),
           all_page_containers: document.querySelectorAll("[data-vivliostyle-page-container]").length };
})`

// transformScript replaces every sentinel in every inline style value of the
// laid-out pages and in every CSSOM rule of the viewer document (the
// renderer keeps paint it cannot write inline, such as ::marker, in style
// rules), swaps theme images, records an undo log and reports any sentinel
// left in inline values, style rules or computed paint values of elements
// and their ::marker, ::before, ::after and ::first-letter boxes.
const transformScript = `(async function ({ selector, replace, images, sentinels }) {
  const pages = [...document.querySelectorAll(selector)];
  const undo = window.__bibliomaticsUndo = [];
  const swap = (v) => {
    let out = v;
    for (const [from, to] of replace) if (out.includes(from)) out = out.split(from).join(to);
    return out;
  };
  const has = (v) => sentinels.some((s) => v.includes(s));
  let replaced = 0, replacedRules = 0;
  for (const page of pages) {
    for (const el of [page, ...page.querySelectorAll("*")]) {
      for (const p of [...el.style]) {
        const v = el.style.getPropertyValue(p);
        const next = swap(v);
        if (next === v) continue;
        const priority = el.style.getPropertyPriority(p);
        undo.push(["style", el, p, v, priority]);
        el.style.setProperty(p, next, priority);
        replaced++;
      }
    }
  }
  // Every style rule reachable from the document's sheets, nested rules
  // (media, supports, layer, nesting, page margins) included.
  const sheets = [...document.styleSheets, ...(document.adoptedStyleSheets || [])];
  const rules = [];
  const collect = (list) => {
    for (const rule of list || []) {
      rules.push(rule);
      let nested = null;
      try { nested = rule.cssRules; } catch (e) { nested = null; }
      if (nested) collect(nested);
    }
  };
  for (const sheet of sheets) {
    let list = null;
    try { list = sheet.cssRules; } catch (e) { list = null; }
    collect(list);
  }
  for (const rule of rules) {
    const style = rule.style;
    if (!style) continue;
    for (const p of [...style]) {
      const v = style.getPropertyValue(p);
      const next = swap(v);
      if (next === v) continue;
      const priority = style.getPropertyPriority(p);
      undo.push(["style", style, p, v, priority, true]);
      style.setProperty(p, next, priority);
      replacedRules++;
    }
  }
  const keys = Object.keys(images || {}).sort((a, b) => b.length - a.length);
  const loads = [];
  let swapped = 0;
  for (const img of document.querySelectorAll(selector + " img")) {
    const url = new URL(img.getAttribute("src"), document.baseURI);
    const key = keys.find((k) => url.pathname.endsWith("/" + k));
    if (key === undefined) continue;
    undo.push(["src", img, img.getAttribute("src")]);
    img.setAttribute("src", images[key]);
    loads.push(img.decode().then(() => null, (e) => key + ": " + e));
    swapped++;
  }
  const errors = (await Promise.all(loads)).filter(Boolean);
  const residue = [];
  let count = 0;
  const report = (text) => { count++; if (residue.length < 20) residue.push(text); };
  const paint = ["color", "background-color", "border-top-color", "border-right-color", "border-bottom-color",
    "border-left-color", "outline-color", "text-decoration-color", "text-emphasis-color", "column-rule-color",
    "caret-color", "-webkit-text-stroke-color", "-webkit-text-fill-color", "fill", "stroke", "stop-color",
    "flood-color", "lighting-color", "box-shadow", "text-shadow", "color-scheme", "opacity", "stroke-width"];
  const checkStyle = (cs, where) => {
    for (const p of paint) {
      const v = cs.getPropertyValue(p);
      if (v && has(v)) report(where + " " + p + ": " + v);
    }
  };
  for (const rule of rules) {
    if (rule.style && has(rule.style.cssText)) report("rule " + (rule.selectorText || rule.cssText.slice(0, 60)));
  }
  for (const page of pages) {
    for (const el of [page, ...page.querySelectorAll("*")]) {
      for (const p of [...el.style]) {
        const v = el.style.getPropertyValue(p);
        if (has(v)) report("inline " + el.localName + " " + p + ": " + v);
      }
    }
    for (const el of page.querySelectorAll("[data-vivliostyle-bleed-box], [data-vivliostyle-bleed-box] *")) {
      const cs = getComputedStyle(el);
      checkStyle(cs, "computed " + el.localName);
      if (cs.display.includes("list-item")) checkStyle(getComputedStyle(el, "::marker"), "computed " + el.localName + "::marker");
      for (const pseudo of ["::before", "::after", "::first-letter"]) {
        const ps = getComputedStyle(el, pseudo);
        if (pseudo === "::first-letter" || (ps.content && ps.content !== "none" && ps.content !== "normal")) {
          checkStyle(ps, "computed " + el.localName + pseudo);
        }
      }
    }
  }
  return { replaced, replaced_rules: replacedRules, images: swapped, image_errors: errors, residue, residue_count: count };
})`

// restoreScript undoes the last transform.
const restoreScript = `(async () => {
  const undo = window.__bibliomaticsUndo || [];
  const loads = [];
  for (const entry of undo.reverse()) {
    if (entry[0] === "style") {
      const [, target, p, value, priority, isRule] = entry;
      const style = isRule ? target : target.style;
      if (value === "") style.removeProperty(p); else style.setProperty(p, value, priority);
    } else {
      const [, img, src] = entry;
      img.setAttribute("src", src);
      loads.push(img.decode().catch(() => null));
    }
  }
  await Promise.all(loads);
  window.__bibliomaticsUndo = [];
  return undo.length;
})()`
