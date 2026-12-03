# Security policy

The project is pre-release. There are no stable supported versions yet. See [trust and safety boundaries](docs/security.md) for the current threat model.

Report suspected vulnerabilities privately. Use GitHub's private vulnerability reporting for this repository if enabled; otherwise contact a maintainer privately through a verified channel. Do not post exploit details, credentials or private manuscript data in public issues. Include the affected revision, environment, minimal reproduction, expected/observed behavior and impact. Use synthetic data where possible.

Read-only inspection is designed for trusted local workspaces, not hostile concurrent writers or multi-tenant use. Example, rendering and evidence-plan execution are trusted operations. Planned MCP/Studio transport security will have its own acceptance gates. No automated check grants release approval.
