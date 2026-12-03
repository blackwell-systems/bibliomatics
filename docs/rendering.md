# Render cache and visual comparisons

The toolkit provides independent commands rather than mandating a renderer.

Render cache example:

    python3 -m technical_book_toolkit.rendercache --root . --input book/chapter.adoc --input book/style --output build/chapter.pdf --identity 'renderer=v1;fonts=v1;os=linux' -- renderer book/chapter.adoc -o '{output}'

The command must create a single nonempty file at the placeholder path. The cache fingerprints all declared input file contents, argv and the supplied toolchain identity. A corrupt artifact or changed input triggers a rebuild. Failed rendering preserves an existing artifact. Inputs must not include the output directory. Use --force for full release verification. Consumers must declare all inputs, including fonts, lockfiles, cross-reference context, renderer settings, generated figures and other relevant dependencies. The cache does not infer external dependencies, lock concurrent writers, or establish renderer determinism. Use one writer per output.

Visual comparison example (requires Poppler pdftoppm):

    python3 -m technical_book_toolkit.visualcheck approved.pdf candidate.pdf --dpi 96 --report build/visual.json

Comparison checks page count, dimensions and per-page RGB pixel change fraction, rasterized at the same DPI. A pixel is changed if any channel differs by more than --channel-threshold. Each page must satisfy --allowed-changed-fraction (0–1); defaults are exact comparison. Keep approved baselines under review, not automatically regenerated on CI failure. Use a consistent renderer, font and Poppler environment; do not interpret a match as proof of layout quality or accessibility. A visual change can be intentional; inspect it and explicitly approve a replacement baseline. Missing baselines must not be called a successful regression comparison.
