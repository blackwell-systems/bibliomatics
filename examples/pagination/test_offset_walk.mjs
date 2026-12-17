// Property test: the offset-walk patch returns the same element as the
// original getFirstInFlowElementAtOrAfter filter on random documents.
// Uses the renderer's own jsdom fork; no browser. Run: node test_offset_walk.mjs
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";

const require = createRequire(import.meta.url);
const { JSDOM } = require("@vivliostyle/jsdom");
const ATTR = "data-offset";

// Mirror of Core 2.45.1 xml-doc.ts getElementOffset: lazy pre-order offsets,
// elements count one and text nodes count their length.
class XmlDoc {
  constructor(root) { this.last = root; this.lastOffset = 1; root.setAttribute(ATTR, "0"); }
  getElementOffset(element) {
    const cached = element.getAttribute(ATTR);
    if (cached) return parseInt(cached, 10);
    let offset = this.lastOffset, last = this.last;
    while (last !== element) {
      let next = last.firstChild;
      if (!next) {
        for (;;) {
          next = last.nextSibling;
          if (next) break;
          last = last.parentNode;
          if (last == null) throw new Error("Internal error");
        }
      }
      last = next;
      if (next.nodeType === 1) { next.setAttribute(ATTR, String(offset)); ++offset; }
      else offset += next.textContent.length;
    }
    this.lastOffset = offset; this.last = element;
    return offset - 1;
  }
}

// Extract both filters from the patch definitions so the test checks the
// exact text that is applied to the bundle.
const source = readFileSync(new URL("./renderer_patch.py", import.meta.url), "utf8");
const literal = (name) => {
  const block = source.match(new RegExp(`${name} = \\(([\\s\\S]*?)\\)\\n`))[1];
  return [...block.matchAll(/"((?:[^"\\]|\\.)*)"/g)].map((m) => m[1]).join("");
};
const filterOf = (text) => new Function("t", `return {${text}};`);

function makeDoc(seed) {
  let state = seed >>> 0 || 1;
  const rand = (n) => {
    // xorshift32 in 32-bit integer arithmetic.
    state ^= state << 13; state >>>= 0;
    state ^= state >>> 17;
    state ^= state << 5; state >>>= 0;
    return state % n;
  };
  const dom = new JSDOM("<!DOCTYPE html><html><body></body></html>");
  const doc = dom.window.document;
  const grow = (parent, depth) => {
    const count = 1 + rand(depth > 3 ? 3 : 6);
    for (let i = 0; i < count; i++) {
      if (rand(4) === 0) { parent.appendChild(doc.createTextNode("x".repeat(rand(5)))); continue; }
      const kind = ["div", "span", "p", "aside", "section"][rand(5)];
      const el = doc.createElement(kind);
      if (rand(6) === 0) el.setAttribute("data-flow", "out");
      parent.appendChild(el);
      if (depth < 5 && rand(3) !== 0) grow(el, depth + 1);
    }
  };
  grow(doc.body, 0);
  return { dom, doc };
}

let checks = 0, visits = 0, rejected = 0, found = 0;
for (let seed = 1; seed <= 300; seed++) {
  const { dom, doc } = makeDoc(seed);
  const NodeFilter = dom.window.NodeFilter;
  globalThis.NodeFilter = NodeFilter;
  const xmldoc = new XmlDoc(doc.documentElement);
  const ctx = {
    xmldoc,
    isNormalFlowElement: (el) => el.getAttribute("data-flow") !== "out",
    isInlineLevelElement: (el) => el.localName === "span",
  };
  const all = [...doc.body.querySelectorAll("*")];
  const max = all.length ? xmldoc.getElementOffset(all[all.length - 1]) + 3 : 3;
  for (let target = 0; target <= max; target++) {
    const results = ["ORIGINAL", "PATCHED"].map((name) => {
      // acceptNode uses `this` (the page layout instance) and `t` (target).
      const filter = filterOf(literal(name)).call(ctx, target);
      const bound = { acceptNode: (node) => {
        const result = filter.acceptNode(node);
        if (name === "PATCHED") { visits++; if (result === NodeFilter.FILTER_REJECT) rejected++; }
        return result;
      } };
      return doc.createTreeWalker(doc.body, NodeFilter.SHOW_ELEMENT, bound).firstChild();
    });
    if (results[0]) found++;
    if (results[0] !== results[1]) {
      throw new Error(`seed ${seed} target ${target}: original ${results[0]?.outerHTML} patched ${results[1]?.outerHTML}`);
    }
    checks++;
  }
}
if (found < checks / 2 || rejected < visits / 10) throw new Error("test documents too small to exercise the patch");
console.log(`offset-walk patch matched the original filter in ${checks} searches ` +
  `(${found} found an element; ${visits} patched filter calls, ${rejected} rejections)`);
