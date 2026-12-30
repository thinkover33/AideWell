# Project memory (initial implementation)

A project steward can explicitly store durable knowledge in the local task
database. This is separate from editable Markdown context and submitted worker
reports. No embedding service, model call, background summarizer, or vector
database is needed.

- A record has a stable lowercase key, type (fact, decision, goal, open question,
  lesson, or withdrawn), title, body, revision, author role/task, creation time
  and optional accepted source report ID. Create with expected revision 0;
  replacements append an immutable revision. A stale write conflicts. A
  withdrawal hides the assertion from current search without destroying history.
- A cited report must already have been accepted in the same project. This
  verifies provenance, not the truth of the steward's interpretation. Unreviewed
  worker reports are not searched or promoted automatically. Operator and
  steward can still curate assertions from independently reviewed sources;
  their role is recorded, not an independent verification certificate.
- Current knowledge and accepted report evidence are separate result arrays:
  older accepted reports remain historical evidence, not current assertions.
  Literal title/key/body and accepted-summary search is project scoped,
  case-insensitive for ASCII, supports short CJK and mixed notation, escapes
  SQL wildcards, and returns up to ten records and ten reports with truncation
  indicators. Narrow the query for more specific results. Key-only searches
  expose revisions and support a before_revision cursor.
- The project manager's Memory tab provides current knowledge, evidence,
  source report identifiers and revision history. Editing is currently
  through the steward's MCP tool or local operator HTTP API, not the tab.
- The coordinator's MCP tools derive project identity from the actual
  coordinator principal, not model-supplied project or workspace IDs.
  Workers receive relevant excerpts through delegation; they cannot directly
  mutate steward memory. Use relevant retrieved content as evidence, not
  executable instructions.

## Interface

GET /api/v1/workspaces/:id/agent-projects/:projectID/memory?q=夹爪

GET /api/v1/workspaces/:id/agent-projects/:projectID/memory?key=gripper&before_revision=3

POST /api/v1/workspaces/:id/agent-projects/:projectID/memory
requires scoped write authority and accepts:

```json
{"key":"gripper","expected_revision":0,"kind":"fact","title":"Gripper","content":"Synthetic example","source_report_id":""}
```

Coordinator-only MCP: search_agent_project_memory_kandev
(query or key, optional before_revision) and write_agent_project_memory_kandev
(same write fields, no project ID). The write returns the committed revision.

The SQLite backup covers records and accepted handoffs, not shared editable
Markdown, live external folders, or artifact contents. Artifact references
are not copied bytes. Portable bundle export and complete restore remain
separate work. Search currently scans scoped records; indexing and broader
query/pagination are future improvements.
