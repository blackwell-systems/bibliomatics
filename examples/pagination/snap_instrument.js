// Snap probe (research): inject linked probes into chosen page containers so
// a print records where Chrome's floored destination tops jump. Called with
// {pages: [page index...], base: px, count: n} as `args`; each probe sits at
// top base + j/512 px of its page container (the layout unit inside the
// viewer's 8x zoomed page), with a link to it so the printed PDF names it
// "snapprobe-<page>-<j>". Absolutely positioned: the page's own layout does
// not change. Returns how many probes were injected.
(args) => {
  const PAGES = "#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]";
  const pages = [...document.querySelectorAll(PAGES)];
  let n = 0;
  for (const k of args.pages) {
    const page = pages[k];
    if (!page) continue;
    const box = document.createElement("div");
    box.className = "snapprobe";
    for (let j = 0; j < args.count; j++) {
      const id = `snapprobe-${k}-${j}`;
      const target = document.createElement("div");
      target.id = id;
      target.style.cssText = `position:absolute;left:0;top:${args.base + j / 512}px;width:1px;height:0;margin:0;padding:0;border:0`;
      const link = document.createElement("a");
      link.href = "#" + id;
      link.textContent = ".";
      link.style.cssText = "position:absolute;left:1px;top:1px;font-size:1px;line-height:1px;color:transparent";
      box.append(target, link);
      n++;
    }
    page.append(box);
  }
  return n;
}
