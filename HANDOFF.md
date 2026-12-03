# Development handoff

## Checkpoint

The native Go rewrite supersedes the Python package-only implementation and contains the earlier edition-parser compatibility branch in its ancestry. The full native pre-cleanup verification passed at [52ae162](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47002876158), and the isolated native Docker audit passed at [47002876026](https://github.com/blackwell-systems/technical-book-toolkit/actions/runs/47002876026). The Python reference implementation is now removed from the candidate tree; history retains it for comparison. No production consumer is migrated automatically.

## Next work

1. Verify the Python-free candidate in CI and run the new standard-library book end-to-end on that exact pin, including both PDF themes and numeric print references.
2. Consolidate the toolkit and book development branches into main after verified consumer integration; do not force or overwrite main.
3. Improve scanner/parser parity and inline extraction. Run legacy manuscript audits in disposable checkouts; do not alter published books or auto-baseline integrity errors.
4. Establish a language-neutral API inventory contract and finish release verification and license approval.

Record exact commits and evidence at each checkpoint. See ROADMAP.md and docs/architecture.md.
