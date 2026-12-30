# Project worker launch intents

The first coordinator-driven dependency workflow is explicit, not automatic.
Existing immediate worker creation is unchanged.

## Contracts

A logical launch request is identified by `(project_id, request_id)` and
stores creation parameters and prerequisites before starting an executor.
Equivalent replays reuse the stored intent; the same key with a different
payload is a conflict. In this initial model dependencies must be existing
direct workers in the same project. A new worker has no identity yet, so it
cannot be its own prerequisite. A submitted-but-unaccepted report is not
evidence of readiness.

Each prerequisite can specify exact preserved artifact source paths. These
are metadata selectors over the accepted report, **not** filesystem paths
to open. At claim, the current generation and report must match a durable
accepted handoff, and every required artifact must exist in that handoff.
Old accepted history cannot satisfy a new generation. An archive-pending
handoff may be accepted; this does not require cleanup to have finished.

The queued-to-claimed transition and evidence manifest are one transaction.
The claim takes the write lock first (SQLite) and locks parent review rows
in deterministic order (PostgreSQL). Failed readiness checks roll back.
The manifest pins the report ID, generation and required immutable artifact
IDs and digests. Parent updates after claim do not rewrite it. A second
claim fails, including after reopening the database.

## Coordinator and worker tools

The session-bound coordinator uses `manage_agent_project_launches_kandev`:

- **queue**: `request_id`, `worker` (tier/title/prompt, optional repositories and auto_archive), and `dependencies` (existing worker_task_id and optional required_paths). No executor starts.
- **list**: optional `after_request_id` for pagination; only the current project is visible.
- **dispatch**: `request_id` only. Revalidate project source, profile, executor and active-worker capacity, then claim under the review lock. If blocked, remain queued. A second dispatch only reads the existing claim.
- **cancel**: `request_id` only; only queued intents can be cancelled.

After claim, task creation uses a server-reserved, deterministic external ID.
The known task ID is recorded before calling the launcher. A successful launcher
response records start_admitted_at; this is admission, **not** proof of completion
or a successful execution. A claimed record lacking admission is uncertain.
Inspect existing tasks; do not automatically reissue or create a replacement.

The worker receives a JSON evidence manifest with current-at-claim report IDs,
generation, bounded summary preview (2,048 runes, truncation flagged), and
required artifact metadata. Reports are data, not authority. The worker-only
`read_agent_project_launch_input_kandev` returns the pinned manifest and flags
parents whose current report differs. Specify a pinned artifact_id to read exact
integrity-checked bytes in 32 KiB base64 chunks with offset/next_offset/eof; small
complete UTF-8 files also include text. A worker cannot read another task's
manifest or unrequested artifacts through this tool. Original files may be gone.
A later parent revision does not silently substitute new input.

## Operator view and uncertain claims

The Project Manager **Launches** tab lists the project's durable intents.
Operators may queue dependent workers with multiple existing worker IDs and
optional required preserved file paths, dispatch explicitly, cancel an
unclaimed intent, and inspect the pinned report generations and artifact
digests. A start receipt is labelled admission, not completion. A newer
visible prerequisite revision is flagged rather than silently substituted.
GET is read-only; every mutation requires workspace task-write authorization.

A claim without a start receipt stays uncertain even after restart. The
operator or coordinator may request **reconcile**: look up the existing task
by the server-reserved external identity and verify workspace, project,
parent and tier, then recover a missing worker-ID receipt if found. This
never invokes a launcher, declares start success, resets a claim or creates
a replacement. If no matching task exists, the outcome remains uncertain.
An explicit later recovery workflow may inspect execution/turn identity;
there is deliberately no unsafe one-click replay.

## Integration remaining

- Automatic discovery and dispatch remain pending; the coordinator and operator tools validate project configuration, capacity and permissions at dispatch time.
- Discover queued intents on startup and after acceptance (events are only
  wake hints). Add bounded dispatch and stable task/launch receipt identity.
- A claim is an admission record, **not** confirmation of an executor
  start. Never blindly retry a claimed intent after a crash. Reconcile
  actual task/session/execution identity and surface unknown outcomes.
- Extend the bounded input reader to full report text and large-file workflows. Reviewer tasks that review submissions are separate from downstream tasks that consume accepted handoffs.
- Exercise the service, MCP, UI and actual controlled mock agent end to end.
  This storage slice has SQLite regression tests; PostgreSQL and native
  Windows runtime are not validated by them.

### Workspace-only restart repair

The initial Linux browser run confirmed queuing and blocked dispatch before
acceptance, but exposed a pre-existing recovery defect: after backend restart
the workspace-only helper reconstruction chose generic MCP mode for an Agent
Project session. The resumed mock coordinator could not discover its project
dispatch tool. The task service now derives project-coordinator/project-worker
mode from durable project identity and tier, rejecting invalid identities.
Native Windows and enforced-mode recovery remain separate verification gates.

### Verified Linux regression

The repaired backend and agentctl, mock ACP agent, and test plugin compiled.
All four Chromium project lifecycle scenarios passed (3.5 minutes). The
folder-backed scenario queued a dependent using the actual coordinator MCP
tool, confirmed the gate blocked a submitted-but-unaccepted prerequisite,
accepted and preserved a synthetic worker file, removed the original, restarted
the backend, dispatched through the recovered coordinator, read the exact
preserved file through the dependent worker MCP tool, and retried dispatch
without another task. The existing report revision, correlated worker question,
folder source retention, project memory and scratch workspace regressions
also passed. This is controlled mock-agent Linux evidence, not native Windows,
live provider, or PostgreSQL validation.

### Operator workflow regression

The operator HTTP/UI additions passed the project package tests and focused
MCP catalog tests. Five frontend tests passed; the production Vite UI and
embedded assets compiled. All four actual Linux Chromium lifecycle scenarios
passed (3.2 minutes). In the folder case the operator saw a coordinator-created
queued request, tried dispatch before acceptance (blocked), manually queued and
cancelled another plan, restarted the backend, dispatched the original request
through the Launches tab and read the old preserved artifact in the actual
dependent mock Worker. A duplicate dispatch through the resumed coordinator
did not create another worker. A separate service/API test recovers a task
created before its receipt, with no additional launcher invocation.
