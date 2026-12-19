// Origin probe (research): measure the CLI's laid-out viewer just before it
// prints. Preloaded into the pinned Vivliostyle CLI 11.6.1 process with
//   ORIGIN_SPEC=spec.json node --import origin_hook.mjs cli.js build ...
// The appearances hook path's loader (internal/appearance/assets/loader.mjs)
// routes the CLI's page.pdf and postProcessPDF calls and its wait for network
// idle through the globals below; this hook prints and
// post-processes exactly as the CLI would and only adds:
//   - when the page's print media query first matches (the CLI's
//     emulateMediaType("print")), how far layout had progressed;
//   - origin_measure.js evaluated in the page right before page.pdf.
import { register } from "node:module";
import fs from "node:fs";

const spec = JSON.parse(fs.readFileSync(process.env.ORIGIN_SPEC, "utf8"));
register("../../internal/appearance/assets/loader.mjs", import.meta.url, { data: { chunk: spec.chunk, sha256: spec.sha256 } });
const measureScript = fs.readFileSync(new URL("./origin_measure.js", import.meta.url), "utf8");

// Record, in the page, the first time print media matches.
const FLIP = `(() => {
  const PAGES = "#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]";
  const q = matchMedia("print");
  const note = () => { if (window.__originFlip) return;
    window.__originFlip = { ms: performance.now(), pages: document.querySelectorAll(PAGES).length,
      ready: window.coreViewer ? String(window.coreViewer.readyState) : "" }; };
  if (q.matches) note(); else q.addEventListener("change", (e) => { if (e.matches) note(); });
})()`;

globalThis.__pl4Layout = (page) => {
  // The page has navigated; the CLI waits for network idle next.
  page.evaluate(FLIP).catch(() => {});
};

globalThis.__pl4Pdf = async (page, options) => {
  const measured = await page.evaluate(measureScript);
  measured.pdf_options = options;
  fs.writeFileSync(spec.report, JSON.stringify(measured) + "\n");
  const pdf = await page.pdf(options);
  if (spec.instrument) {
    // A second, side print with linked probes injected (snap_instrument.js);
    // the probes are removed again before the CLI continues with its own PDF.
    const instrument = fs.readFileSync(new URL("./snap_instrument.js", import.meta.url), "utf8");
    measured.probes = await page.evaluate(`(${instrument})(${JSON.stringify(spec.instrument.sets)})`);
    fs.writeFileSync(spec.instrument.output, await page.pdf(options));
    await page.evaluate(() => { for (const n of document.querySelectorAll(".snapprobe")) n.remove(); });
    fs.writeFileSync(spec.report, JSON.stringify(measured) + "\n");
  }
  return pdf;
};

globalThis.__pl4PostProcess = (postProcessPDF, args) => postProcessPDF(args);
