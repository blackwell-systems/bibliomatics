# Real public demonstrations

The public synthetic [publishing fixture](../../examples/acceptance/README.md) is executed in CI. It creates sealed evidence, renders light and dark editions, validates print indexes and exercises the actual embedded Studio in Chrome.

## Studio browser captures

The accepted [G1 workflow run](https://github.com/blackwell-systems/bibliomatics/actions/runs/47079854029) contains the [public-publishing-acceptance artifact](https://github.com/blackwell-systems/bibliomatics/actions/runs/47079854029/artifacts/15706476813). Download it and inspect:

| File within artifact | View |
| --- | --- |
| build/studio-overview.png | Recorded publication overview |
| build/studio-readiness.png | Manual review and recorded readiness |
| build/studio-editions.png | Receipt-bound light/dark rendered page comparison |

These are real captured images, not mockups. Workflow artifacts expire; use a newer successful public publishing run if the archived artifact is unavailable. The capture source is [studio-browser.mjs](../../examples/acceptance/studio-browser.mjs). Current captures of all six views, in the redesigned Studio, are pinned in [assets/screenshots](../../assets/screenshots/README.md) with a provenance manifest. The README gallery instead shows four views of the author's Go standard library reference, published with the author's permission and recorded in `assets/screenshots/book/provenance.json`.

## Reproduce a demonstration

Run the [public fixture](../../examples/acceptance/README.md) with its pinned prerequisites and the actual browser acceptance script from the repository root as documented in the [publishing workflow](../../.github/workflows/publishing-acceptance.yml). Do not capture a launch credential or private manuscript. For an introductory success/failure example, use the [small quickstart](../quickstart.md); for dependency impact, use the [inspection quickstart](../inspection-quickstart.md); for MCP, follow [first agent workflow](../first-agent-workflow.md).

See [Studio acceptance](../studio-acceptance.md) for actual verified scope. A screenshot is not a new verification receipt or accessibility certification.

## Pin current screenshots for the README

The [screenshot import helper](../../scripts/import-studio-captures.sh) copies the six exact captures from an explicitly selected successful main-branch integrated rehearsal into [assets/screenshots](../../assets/screenshots/README.md), with a provenance manifest. It checks relevant source freshness, names, PNG headers and viewport. Maintainers must visually review and commit them; it does not push or generate images. The older G1 archive above predates the current branding, so do not use it for the new README gallery. Use a verified capture with all six views.

For a standalone prerequisite example with a deliberate failure, see [concept dependencies](../../examples/concept-dependencies/README.md).

The [six-view integrated rehearsal](https://github.com/blackwell-systems/bibliomatics/actions/runs/47148389947) passed at 1a138f2. Its [public publishing artifact](https://github.com/blackwell-systems/bibliomatics/actions/runs/47148389947/artifacts/15747017592) contains all six 1280×900 Studio PNGs. Visual inspection confirmed current Bibliomatics branding on the overview and the intended concept, coverage, edition, impact and readiness views. These captures show incomplete coverage and manual review required, not a released product or a fully approved publication. Repository import remains pending; use a current successful source-compatible run for pinned assets.
