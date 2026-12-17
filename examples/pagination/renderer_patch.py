"""Research-only patches to the pinned Vivliostyle viewer bundle.

Vivliostyle Core is AGPL-3.0; these exact-text patches apply to the isolated
research installation under node_modules only, are recorded here in full, and
are never distributed or used by the Bibliomatics core. A patch applies only
when the bundle digest matches the pinned release, so another version is never
modified silently.

offset-walk: getFirstInFlowElementAtOrAfter (Core 2.45.1 ops.ts:1280) finds the
first block element at or after a document offset with a TreeWalker whose
filter returns FILTER_SKIP for every earlier element, so each call visits every
element before the current page and page layout becomes quadratic in document
length. Element offsets increase in document order, so every node inside an
element's subtree has an offset below that of the next element after the
subtree. When that following element's offset is at or below the target, no
node in the subtree can be accepted and the subtree is rejected whole. Elements
the original filter would accept or descend into are treated identically.
"""
import argparse
import hashlib
from pathlib import Path

HERE = Path(__file__).resolve().parent
BUNDLE = HERE / "node_modules/@vivliostyle/viewer/lib/js/vivliostyle-viewer.js"
PINNED = "fcc36dd47511a72b8bde992d39bafd8685138da408e1426d26567d5623ae55c8"

ORIGINAL = ("acceptNode:e=>{let i=e;return this.isNormalFlowElement(i)?this.isInlineLevelElement(i)||"
            "this.xmldoc.getElementOffset(i)<t?NodeFilter.FILTER_SKIP:NodeFilter.FILTER_ACCEPT:"
            "NodeFilter.FILTER_REJECT}")
PATCHED = ("acceptNode:e=>{let i=e;if(this.xmldoc.getElementOffset(i)<t){let n=i;"
           "for(;n&&!n.nextElementSibling;)n=n.parentElement;"
           "if(n&&this.xmldoc.getElementOffset(n.nextElementSibling)<=t)return NodeFilter.FILTER_REJECT}"
           "return this.isNormalFlowElement(i)?this.isInlineLevelElement(i)||"
           "this.xmldoc.getElementOffset(i)<t?NodeFilter.FILTER_SKIP:NodeFilter.FILTER_ACCEPT:"
           "NodeFilter.FILTER_REJECT}")
PATCHES = {"offset-walk": [(ORIGINAL, PATCHED)]}


def digest(data):
    return hashlib.sha256(data).hexdigest()


def apply(name, bundle=BUNDLE):
    text = bundle.read_text()
    if digest(text.encode()) != PINNED:
        raise RuntimeError("viewer bundle is not the pinned release; refusing to patch")
    for old, new in PATCHES[name]:
        if text.count(old) != 1:
            raise RuntimeError(f"patch {name}: expected exactly one match")
        text = text.replace(old, new)
    bundle.write_text(text)
    return digest(text.encode())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("patch", choices=sorted(PATCHES))
    args = parser.parse_args()
    print(apply(args.patch))


if __name__ == "__main__":
    main()
