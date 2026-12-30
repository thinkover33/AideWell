# AideWell roadmap

This is an initial direction, not a release commitment. Validate the baseline before redesigning it.

## Milestone 0 — reproducible baseline

- [x] Establish a pinned build/test toolchain, Linux/Windows x64 development bundle path and development instructions.
- [x] Compile both Windows x64 executables and pass the direct Linux backend HTTP/restart smoke test.
- [ ] Validate the supervisor launcher and Windows runtime; the cloud sandbox currently blocks UNIX IPC used by the Linux launcher and Wine.
- [x] Verify the local Agent Project worker → report → acceptance → history flow in Chromium against the actual backend and a controlled mock ACP agent.
- [x] Verify a worker report revision, stale-report rejection and accepted-revision history after a backend restart with the controlled mock ACP agent.
- [x] Verify the primary coordinator conversation receives a held worker question, sends a correlated MCP answer, and the worker resumes into an accepted report with a controlled mock ACP agent.
- Verify real compatible agents and make the primary coordinator conversation clear when additional sessions exist.
- Isolate defaults, disable upstream self-updates and native service management for the portable trial; review inherited desktop and remote installer identities separately.
- Audit product-specific integrations, disabled experimental features and upstream-specific publishing configuration before activating them.

## Milestone 1 — durable project workspace

- [x] Verify explicitly selected repository-free task roots, shared context, isolation, fail-closed ownership and recovery in lifecycle tests.
- [x] Validate the complete scratch-project creation, delegation, report and restart flow in Chromium with controlled mock ACP. The local scratch source requires no configured Git repository; linked existing folders are a separate next capability.
- [x] Support repository-backed, repository-free scratch, and linked local-folder/research projects while retaining isolated task roots. Verify a live folder link, no alternate per-task source, and source retention after deleting a test project.
- Add explicit relinking of a missing/moved folder through revision-checked project settings, with no automatic substitution of an unrelated directory.
- [x] Initial structured memory: project-scoped curated assertions, immutable revisions, source report references, separate accepted evidence search, steward MCP and operator API/Memory tab. Preserve owned artifact bytes, richer memory management and portable export in subsequent work.
- [x] Verify project-scoped retrieval of current curated assertions and separate accepted reports (including CJK and mixed notation, rejecting unaccepted/cross-project sources); browser retrieval after real backend restart.
- Validate steward retrieval and curation with live model providers and renewed sessions, and provide richer operator memory editing and artifact provenance.
- Support complete backup and restore of project records and context. See [project durability design and acceptance gates](docs/AIDEWELL-PROJECT-DURABILITY.md).

## Milestone 2 — reliable delegation

- Reuse the existing task, session, executor, report, and review primitives.
- Distinguish evidence submitted, accepted current revision, and executor outcome. Add explicit task dependencies and review gates without making review tasks wait on their own approval.
- [x] Foundation: persist logical launch intent and atomically claim it against all current accepted prerequisite reports and required preserved artifacts. See [launch intent contracts](docs/AIDEWELL-PROJECT-LAUNCH-INTENTS.md).
- [x] Coordinator MCP explicit queue/list/dispatch/cancel with durable task identity and admission receipt; worker scoped pinned evidence/artifact reads.
- [x] Operator Launches tab with explicit queue/dispatch/cancel, pinned input visibility, and recovery of an already-created task identity without triggering another start.
- Wire opt-in automatic queued-intent discovery and dispatch, and explicit execution-outcome reconciliation; avoid automatic duplicate execution of expensive jobs.
- [x] Initial explicit preservation of bounded worker-generated files at acceptance, versioned bytes and integrity-checked download. Extend to larger immutable artifacts and guard automatic cleanup of all owned outputs.

## Milestone 3 — first-class remote execution

See [remote project contracts and acceptance gates](docs/AIDEWELL-SSH-PROJECTS.md).

- [x] Build same-source Linux amd64/arm64 agentctl helpers in both portable bundles, with checksums and no dependency on unrelated upstream downloads.
- [x] Prove ordinary SSH session launch and reconnect to the same remote controller using isolated Linux OpenSSH and controlled ACP turns. Expand coverage to retained journal replay and interrupted project MCP calls.
- [x] Initial local Coordinator + independently placed Linux SSH Scratch Worker, with immutable managed route and executor bindings; verify real-backend Chromium delegation, scoped Chinese project-memory retrieval, report and restart. Remote Git sources remain follow-up.
- [x] Explicit existing Linux SSH folder sources, including non-Git research directories; real Chromium creation, Worker live source write, scoped memory/report, restart and source retention after project deletion. Refuse replacement directory identity on recovery.
- [x] Independently pinned local or SSH Coordinator for Scratch and remote-folder projects, with role-scoped memory/notes writes, delegation across approved executor profiles, and restart regression. Real OpenSSH + Chromium 4/4; local lifecycle 4/4.
- Support remote Git sources and explicit revision-checked relinking of a changed remote folder. Never interpret a local absolute path as a remote path or reclaim a user-owned directory.
- [x] Deliver project notes and accepted memory to remote Scratch Workers via scoped MCP.
- Verify cross-host accepted evidence/artifact dependencies and remote artifact preservation. Preserve journal/native session state where supported.
- [x] Document Linux headless controller and private SSH local forward; real OpenSSH fixture verifies client disconnect/reconnect to the same controller and retrieval of updated project memory. Automatic scheduling while Windows is offline remains separate.
- [x] Append server-owned Coordinator/Worker role instructions on ACP sessions advertising systemPrompt; preserve provider defaults and kickoff fallback. Protocol new/load/resume/reset regression and actual remote ACP mock role tracing passed.
- Verify native Windows-to-Linux operation with a real compatible agent separately from cross-build and mock coverage.

## Milestone 4 — everyday and research workflows

- Add project-level specialist configuration, with explicit resource and permission limits.
- Improve accessible project status, progress reports, and the human's review inbox.
- Validate end-to-end workflows for development, research, and everyday work before adding cross-project stewardship or broader automation.

## Principles

Local-first by default; lightweight before feature breadth; no mandatory cloud service; human oversight; project-level memory and evidence over unbounded chat history. Prefer incremental extension rather than a second orchestration framework.
