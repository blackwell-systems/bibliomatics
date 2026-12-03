# Optional Hugo documentation preview

The existing repository Markdown remains the single source of truth. This build creates an independent temporary Hugo content tree from the tracked files at HEAD, converts ordinary relative links to page routes (or commit-pinned GitHub file links), and renders a local static preview. It does not alter the source guides.

Install Python 3, Git and Hugo. The preview uses the Hugo version installed by the operator; CI records the version used by its Ubuntu package. The toolchain is not yet a pinned distribution contract.

```bash
python3 scripts/build-docs-site.py --output build/docs-site
python3 -m http.server 1313 --bind 127.0.0.1 --directory build/docs-site
```

Visit http://localhost:1313/. Use a fresh output directory on subsequent runs. The separate CI preview checks a project-subpath base URL and rendered internal link destinations and uploads the result for inspection.

Current limits: ordinary Markdown inline links only; raw HTML is disabled; Mermaid is displayed as source until a separately reviewed local renderer is integrated; anchor and external link verification and accessibility review are outstanding. This preview has no external JS, deploy workflow or GitHub Pages configuration. Publication is not authorized by a successful build.
