# AideWell change log

## Unreleased

- Imported the attributed Kandev v0.111.0 baseline under AGPL-3.0 with upstream publishing workflows archived, not activated.
- Added independent local Linux x64 and cross-compiled Windows x64 development bundle tooling; launch wrappers use an AideWell-specific data directory and loopback-only binding.
- Switched the rich output catalog checks to Node's `--import tsx` registration to preserve the same validation without a separate local IPC listener.
- Added an isolated Linux launcher/readiness/workspace restart smoke test. Windows-native execution and the complete AideWell feature set remain explicit delivery gates.
