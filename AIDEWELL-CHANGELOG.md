# AideWell change log

## Unreleased

- Append stable AideWell Coordinator or Worker role instructions from the backend-owned MCP profile on capable ACP sessions (new/load/resume/reset). Preserve existing provider defaults in append mode; older providers retain project kickoff guidance. Controlled ACP wire tests and actual SSH peer role tracing (4/4 Chromium combinations) passed. Instructions do not change server-enforced permissions.
- Document the optional always-on Linux headless controller and Windows browser access via a private SSH local forward. A real, host-key-pinned test closes the client tunnel and reconnects to the same controller after project memory is updated. This does not implement automatic dependent-job scheduling.


- Add independent SSH Coordinator placement for Scratch and existing remote-folder projects. The Coordinator retains a dedicated remote task root, uses role-scoped MCP to edit project notes and curated memory, and delegates Workers independently of its own executor. Real OpenSSH + Chromium covers both local and SSH Coordinators with Scratch and live remote folders (4/4), including SSH Coordinator dispatch to local and remote Workers; local project regression 4/4. Native Windows and live providers remain unverified.

- Add Existing remote folder (SSH) project mode: select a tested SSH executor and an absolute existing Linux folder, choose a local or independently pinned SSH Coordinator, and automatically use that approved remote profile for Workers. The original live folder is linked at `./source` without copying it. Bind verified route and directory device/inode, reject missing, redirected or replaced sources and validate identity on recovery. Real OpenSSH + Chromium tests cover UI creation, source writes, project memory/report, restart and preservation after deletion; native Windows and live model provider validation remain separate.

- Add explicit project-approved Linux SSH Scratch Worker placement with pinned executor, managed connection and verified route. The local Coordinator can delegate to an independent remote task directory, share read-only project notes and curated memory via scoped MCP, and receive a report. A real loopback OpenSSH + backend + Chromium test verifies Chinese memory retrieval, executor identity, task ownership and persistence after controller restart. Remote Git sources and remote artifact preservation remain unsupported.

- Rebrand product-facing UI, localized copy, icons and links while retaining upstream protocol/CLI compatibility and attribution.
- Enable Agent Projects by default across production, development and test profiles; preserve explicit disabling. Clarify that onboarding workflow cards are informational, and guide users to Projects.
- Add an opt-in actual OpenSSH controller fixture with same-process recovery and controlled ACP Agent turns on each side of a transport reconnect; real Windows/provider tests remain separate.

- Include same-source Linux amd64 and arm64 SSH agentctl helpers in portable bundles. Ordinary SSH task execution can resolve these binaries offline; Agent Project routing is a separate milestone.

- Imported the attributed Kandev v0.111.0 baseline under AGPL-3.0 with upstream publishing workflows archived, not activated.
- Added independent local Linux x64 and cross-compiled Windows x64 development bundle tooling; launch wrappers use an AideWell-specific data directory and loopback-only binding.
- Switched the rich output catalog checks to Node's `--import tsx` registration to preserve the same validation without a separate local IPC listener.
- Added an isolated Linux launcher/readiness/workspace restart smoke test. Windows-native execution and the complete AideWell feature set remain explicit delivery gates.

- Isolated the default per-user home from Kandev, disabled inherited release polling/check/apply and native service management, and separated the managed npm runtime install directory. Portable launchers use the same `.aidewell` home as direct launches.

- Extended desktop mock-agent regression coverage to request a report revision, reject stale acceptance, and recover the accepted report after a backend restart. Documented the future project snapshot and portable recovery gates.

- Verified the primary coordinator's held worker-question delivery, correlated MCP reply, worker continuation and report acceptance in the desktop mock ACP browser regression.

- Added repository-free local project workspace foundations with independent task roots and explicit ownership checks. Runtime, focused project/form tests and the real-backend mock ACP browser lifecycle pass, including report acceptance and retained task files after restart. Existing folder links and scratch artifact preservation are not yet implemented.

- Added project-owned linked existing local folders. Coordinator and workers share the explicitly selected live, writable source at `./source` while retaining independent task directories. Prevent generic per-task source overrides; refuse a missing or redirected source, and preserve original folder files on project deletion in the controlled browser regression.

- Added revisioned project memory for curated facts, decisions, goals, open questions and lessons. Coordinator MCP and workspace-scoped API support literal retrieval and optimistic revisions, accepted-report provenance, withdrawal and history. The Memory tab separates current knowledge from historical accepted reports; Chinese short queries and mixed notation work. Verified real mock MCP write/read, API replacement and stale rejection, and browser retrieval after backend restart.

- Added opt-in immutable preservation of small worker-generated files at accepted-report time. The SQLite snapshot includes exact bytes, size and SHA256, separate from external references. History provides an integrity-checked download; different accepted revisions retain independently named IDs even with the same original filename. Missing or unsafe inputs block preservation and acceptance.

- Added the internal project launch-intent store and transactional accepted-prerequisite claims. Immutable manifests pin current report generations and required preserved artifact identities; a duplicate claim cannot launch again. Coordinator admission, runtime dispatch, recovery reconciliation and UI are still to be integrated.

- Added explicit coordinator-managed dependent worker queue/list/dispatch/cancel, server-reserved task identity and a durable start-admission receipt. A claimed intent with uncertain outcome cannot be automatically redispatched. Worker MCP reads the exact pinned input manifest and artifact chunks, with superseded parent indicators. Automatic scheduling, operator views and reconciliation remain follow-up work.

- Added the Project Manager Launches tab and workspace-authorized HTTP API to inspect, queue, dispatch or cancel dependent work. Reconciliation recovers only an already-created task identity from its reserved key; uncertain start outcomes remain uncertain and no replacement is started.

- Added a Windows portable preview guide, per-file bundle checksums and concrete first-run project steps; native Windows runtime remains a separate validation gate.
