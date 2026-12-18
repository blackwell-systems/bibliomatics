// Origin probe (research): what precedes and positions every page container
// in the laid-out viewer, at full precision. Evaluated by the CLI hook
// (origin_hook.mjs) just before page.pdf, and by the driver as --inspect
// after layout. Measures in the current media ("as_is", where the viewer
// shows one page and the others measure as zero), with each page container
// shown on its own in turn ("shown": the in-page top t of every target with
// nothing injected) and under the viewer's own print rules for page
// containers injected ("print_rules").
(async () => {
  const PAGES = "#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]";
  const PROPS = ["margin-top", "margin-left", "padding-top", "padding-left", "border-top-width", "zoom", "transform",
    "transform-origin", "width", "height", "display", "position", "top", "left", "break-after", "max-height",
    "--viv-outputPixelRatio", "--viv-devicePixelRatio", "--viv-outputScale"];
  const style = (el) => {
    if (!el) return null;
    const s = getComputedStyle(el);
    return Object.fromEntries(PROPS.map((p) => [p, s.getPropertyValue(p)]));
  };
  const box = (el) => {
    if (!el) return null;
    const r = el.getBoundingClientRect();
    return [r.x, r.y, r.width, r.height];
  };
  const pages = [...document.querySelectorAll(PAGES)];
  const viewport = document.querySelector("#vivliostyle-viewer-viewport");
  const outer = document.querySelector("[data-vivliostyle-outer-zoom-box]");
  const spread = document.querySelector("[data-vivliostyle-spread-container]");
  const env = {
    print: matchMedia("print").matches, dpr: devicePixelRatio, inner: [innerWidth, innerHeight],
    scroll: [scrollX, scrollY], visual: window.visualViewport ? [visualViewport.scale, visualViewport.offsetTop] : null,
    page_rules: [...document.querySelectorAll("style")].map((s) => s.textContent)
      .filter((t) => /@page\s*\{\s*size/.test(t)).map((t) => t.slice(0, 400)),
    styles: { html: style(document.documentElement), body: style(document.body), viewport: style(viewport),
      outer: style(outer), spread: style(spread), first_page: style(pages[0]), second_page: style(pages[1]) },
    inline: { viewport: viewport && viewport.getAttribute("style"), outer: outer && outer.getAttribute("style"),
      spread: spread && spread.getAttribute("style"), first_page: pages[0] && pages[0].getAttribute("style"),
      second_page: pages[1] && pages[1].getAttribute("style") },
    flip: window.__originFlip || null,
    pages: pages.length,
  };
  // Every inline style inside each page: what the viewer wrote while laying
  // the page out. A digest per page, and the full list for the first pages.
  const digest = async (text) => {
    const b = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
    return [...new Uint8Array(b)].map((x) => x.toString(16).padStart(2, "0")).join("").slice(0, 16);
  };
  const written = [];
  const writtenSample = [];
  for (let i = 0; i < pages.length; i++) {
    const list = [];
    for (const el of pages[i].querySelectorAll("[style]")) list.push(el.getAttribute("style"));
    written.push(await digest(list.join("\n")));
    if (i < 3) writtenSample.push(list);
  }
  const measure = () => {
    const out = { boxes: { html: box(document.documentElement), body: box(document.body), viewport: box(viewport),
      outer: box(outer), spread: box(spread) }, pages: [], targets: [] };
    pages.forEach((p, i) => {
      const pr = p.getBoundingClientRect();
      out.pages.push([pr.top, pr.left, pr.height, pr.width]);
      for (const el of p.querySelectorAll('[id^="viv-id-"]')) {
        const r = el.getBoundingClientRect();
        out.targets.push([el.id, i, r.top - pr.top, r.top, r.left - pr.left]);
      }
    });
    return out;
  };
  const asIs = measure();
  // Each page container shown on its own in the current media, as the
  // viewer shows one page at a time on screen: every target's top relative
  // to its page container, with no rules injected.
  const shown = { targets: [], pages: [] };
  const saved = pages.map((p) => p.getAttribute("style"));
  // Toggle through the attribute text, never the CSSOM: after a CSSOM
  // change, removing the attribute still left an empty one behind in
  // Chrome (TestShownTargetsScriptRestoresStyles).
  const set = (p, i, d) => p.setAttribute("style", (saved[i] ?? "") + "; display: " + d + " !important");
  pages.forEach((p, i) => set(p, i, "none"));
  pages.forEach((p, i) => {
    set(p, i, "block");
    const pr = p.getBoundingClientRect();
    shown.pages.push([pr.top, pr.left, pr.height, pr.width]);
    for (const el of p.querySelectorAll('[id^="viv-id-"]')) {
      const r = el.getBoundingClientRect();
      shown.targets.push([el.id, i, r.top - pr.top, r.top, r.left - pr.left]);
    }
    set(p, i, "none");
  });
  pages.forEach((p, i) => { if (saved[i] === null) p.removeAttribute("style"); else p.setAttribute("style", saved[i]); });
  const rules = document.createElement("style");
  rules.textContent = "[data-vivliostyle-outer-zoom-box],[data-vivliostyle-spread-container]{width:100%!important;height:100%!important}" +
    "[data-vivliostyle-spread-container]{--viv-outputScale:1!important;--viv-devicePixelRatio:1!important;zoom:normal!important;transform:none!important}" +
    "[data-vivliostyle-spread-container] [data-vivliostyle-page-container]{zoom:var(--viv-outputPixelRatio,1);" +
    "transform:matrix(calc(1 / var(--viv-outputPixelRatio,1)),0,5e-324,calc(1 / var(--viv-outputPixelRatio,1)),0,0);" +
    "transform-origin:left top;display:block!important;max-height:100vh}";
  document.head.appendChild(rules);
  const printRules = measure();
  rules.remove();
  return { env, written, written_sample: writtenSample, as_is: asIs, shown, print_rules: printRules };
})()
