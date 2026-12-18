// bibliomatics appearances loader: expose three call sites of a supported CLI build chunk.
//
// The pinned Vivliostyle CLI 11.6.1 lays the publication out once in the
// viewer, prints it with page.pdf and post-processes the buffer (metadata,
// outline, page boxes). This loader rewrites the build chunk in memory, only
// when its digest is the pinned one, so that:
//
//   pdf: await page.pdf({            -> pdf: await globalThis.__pl4Pdf(page, {
//   await postProcessPDF({            -> await globalThis.__pl4PostProcess(postProcessPDF, {
//   await page.waitForNetworkIdle(... -> globalThis.__pl4Layout?.(page, browser); await ...
//
// The globals are defined by hook.mjs. Nothing is written to the
// installation; any other chunk, digest or match count is refused.
import crypto from "node:crypto";

const REWRITES = [
  ["pdf: await page.pdf({", "pdf: await globalThis.__pl4Pdf(page, {"],
  ["await postProcessPDF({", "await globalThis.__pl4PostProcess(postProcessPDF, {"],
  ["await page.waitForNetworkIdle({ signal });",
   "globalThis.__pl4Layout?.(page, browser); await page.waitForNetworkIdle({ signal });"],
];
let pinned;

export async function initialize(data) {
  pinned = data;
}

export function rewrite(source) {
  let text = source;
  for (const [from, to] of REWRITES) {
    const count = text.split(from).length - 1;
    if (count !== 1) {
      throw new Error(`appearances loader: expected one ${JSON.stringify(from)}, found ${count}`);
    }
    text = text.replace(from, to);
  }
  return text;
}

export async function load(url, context, nextLoad) {
  const result = await nextLoad(url, context);
  if (!url.endsWith(`/@vivliostyle/cli/dist/${pinned.chunk}`)) {
    return result;
  }
  const bytes = Buffer.from(result.source);
  const digest = crypto.createHash("sha256").update(bytes).digest("hex");
  if (digest !== pinned.sha256) {
    throw new Error(`appearances loader: ${pinned.chunk} digest ${digest} is not the pinned ${pinned.sha256}`);
  }
  return { ...result, format: "module", source: rewrite(bytes.toString("utf8")), shortCircuit: true };
}
