# Real public demonstrations

The public synthetic [publishing fixture](../examples/acceptance/README.md) is executed in CI. It creates sealed evidence, renders light and dark editions, validates print indexes and exercises the actual embedded Studio in Chrome.

## Studio browser captures

The accepted [G1 workflow run](https://github.com/blackwell-systems/bibliomatics/actions/runs/47079854029) contains the [public-publishing-acceptance artifact](https://github.com/blackwell-systems/bibliomatics/actions/runs/47079854029/artifacts/15706476813). Download it and inspect:

| File within artifact | View |
| --- | --- |
| build/studio-overview.png | Recorded publication overview |
| build/studio-readiness.png | Manual review and recorded readiness |
| build/studio-editions.png | Receipt-bound light/dark rendered page comparison |

These are real captured images, not mockups. Workflow artifacts expire; use a newer successful public publishing run if the archived artifact is unavailable. The capture source is [studio-browser.mjs](../examples/acceptance/studio-browser.mjs). The ongoing documentation work adds coverage, concept relationship and impact views to subsequent captures. Repository-pinned screenshots with provenance remain a separate task.

## Reproduce a demonstration

Run the [public fixture](../examples/acceptance/README.md) with its pinned prerequisites and the actual browser acceptance script from the repository root as documented in the [publishing workflow](../.github/workflows/publishing-acceptance.yml). Do not capture a launch credential or private manuscript. For an introductory success/failure example, use the [small quickstart](quickstart.md); for dependency impact, use the [inspection quickstart](inspection-quickstart.md); for MCP, follow [first agent workflow](first-agent-workflow.md).

See [Studio acceptance](studio-acceptance.md) for actual verified scope. A screenshot is not a new verification receipt or accessibility certification.
