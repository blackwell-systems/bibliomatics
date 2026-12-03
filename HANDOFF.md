# Development handoff

## Verified checkpoint

- Native toolkit is on main at [797388e](https://github.com/blackwell-systems/technical-book-toolkit/commit/797388eefacb1c7492d945513b75766aafd39ff6). Post-merge [native checks](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47003932268) and [Docker audit](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47003932132) passed.
- The Go Standard Library book is on main at 63ed058; [post-merge CI](https://github.com/blackwell-systems/go-standard-library-book/actions/runs/47004033870) passed with the Python-free toolkit pin, including both PDF themes and exact numeric print-index verification.
- Both main trees contain no Python source files. The earlier development branches have no unmerged commits. Existing published and production agents books remain unchanged.
- Public documentation now introduces the native toolkit, command contracts and a runnable synthetic quickstart. Verify documentation CI on the current commit.

## Next work

1. Improve scanner/parser parity and inline extraction, with real Asciidoctor fixtures.
2. Establish a language-neutral API inventory contract.
3. Run legacy manuscript audits in disposable checkouts; do not alter published books or auto-baseline integrity errors.
4. Finish release verification and licensing approval. No stable release until explicitly approved.

Consumer visual design and author-approved PDF baselines are still outstanding. Self-comparison smoke tests are not visual approval.

Keep ROADMAP.md, relevant docs and this handoff current with exact verified commits, evidence and blockers.
