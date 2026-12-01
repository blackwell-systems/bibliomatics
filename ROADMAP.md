# Roadmap

| Capability | State |
| --- | --- |
| Policies, baselines and diagnostic reports | Implemented |
| Generic command, Go, Python, Node and Rust adapters | Implemented; CI verifies actual runtimes when installed |
| Shared document schema and Asciidoctor block extraction | Implemented |
| Quality report, glossary and explicit reference indexes | Implemented |
| Render cache and PDF visual comparison | Implemented |
| Versioned release workflow | Implemented; first tag pending approval |
| Inline print index and CSS page counters | Implemented; consumer PDF verification pending |
| Full legacy compatibility | Pending real checkout and parser parity tests |
| AsciiDoc inline references, index terms and conditional/include semantics | Pending |
| Markdown and other manuscript formats | Pending |
| Language-native public API inventory contract | Pending |
| Full schema validation and CLI plugin discovery | Pending |
| Distribution package and licensing decision | Pending |

Prioritize actual consumer requirements. Keep the generic command route for languages without a native adapter and do not claim a full document parser where only structural extraction exists. A compatibility migration must preserve the previous books' original rendering and release behavior.
