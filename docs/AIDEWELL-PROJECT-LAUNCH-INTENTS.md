# Project worker launch intents

This is the first storage layer for dependency-aware delegation, not yet a
user-facing scheduler. Existing immediate worker creation is unchanged.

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

## Integration remaining

- Expose session-bound coordinator admission and workspace-authorized
  operator views, with project configuration, capacity and permission
  validation at dispatch time. Do not accept executor identity from callers.
- Discover queued intents on startup and after acceptance (events are only
  wake hints). Add bounded dispatch and stable task/launch receipt identity.
- A claim is an admission record, **not** confirmation of an executor
  start. Never blindly retry a claimed intent after a crash. Reconcile
  actual task/session/execution identity and surface unknown outcomes.
- Provide the worker with the pinned evidence and a scoped artifact read
  path; show superseded input evidence, blocked dependencies, cancellation,
  and explicit retry/reconciliation. Reviewer tasks that review submissions
  are separate from downstream tasks that consume accepted handoffs.
- Exercise the service, MCP, UI and actual controlled mock agent end to end.
  This storage slice has SQLite regression tests; PostgreSQL and native
  Windows runtime are not validated by them.
