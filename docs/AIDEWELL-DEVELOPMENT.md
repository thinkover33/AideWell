# AideWell developer build and verification

The upstream Go server embeds the Vite UI; there is no Node runtime dependency
for the packaged local application. This document describes the independent
AideWell development build path, not the original Kandev release service.

## Pinned prerequisites

- Go 1.26.0 (CGO enabled; SQLite FTS5)
- Node.js 24 and pnpm 9.15.9 (see `mise.toml` and `apps/package.json`)
- GNU Make, bash, and a native GCC toolchain for Linux x64
- MinGW-w64 x64 GCC (e.g. Debian `gcc-mingw-w64-x86-64`) for Windows x64 cross-compilation
- Python 3 for the isolated Linux startup/restart smoke test

From Linux x64, use the following. Each output directory must be new. The
portable bundle includes the server, matching local `agentctl` helper, startup
script, license, upstream attribution, and build metadata. It does not include
remote helpers, agent model weights, provider credentials, or desktop installers.

```bash
# Install exact web dependencies and build both web assets and native backend.
scripts/aidewell/build-local-bundle.sh linux-x64 dist/aidewell-linux-dev

# Windows cross-build, reusing the same source revision's embedded frontend.
AIDEWELL_WINDOWS_CC=x86_64-w64-mingw32-gcc \
  scripts/aidewell/build-local-bundle.sh windows-x64 dist/aidewell-windows-dev \
  --skip-install --reuse-web
```

Remove `--skip-install --reuse-web` for an independent build from a fresh
checkout or after changing UI source. `--reuse-web` is a development convenience,
not a release verification strategy. For a distributable build, use a clean
checkout, regenerate assets and set `AIDEWELL_VERSION` to the intended version.
Use local cache variables (e.g. `GOCACHE`, `GOMODCACHE`,
`AIDEWELL_PNPM_STORE_DIR`) outside the source repository as appropriate.

```bash
python3 scripts/aidewell/smoke-local-bundle.py dist/aidewell-linux-dev
(cd apps/backend && go test -tags fts5 ./internal/projects ./internal/mcp/server -count=1)
```

The smoke test uses disposable, synthetic data and exercises the actual
launcher, loopback HTTP readiness, embedded UI, API workspace creation and a
subsequent restart. It does not use real model credentials or demonstrate
manager/worker delegation. The Windows cross-build must be inspected for PE
architecture and required DLLs and separately tested in a Windows runtime;
Linux validation is not a substitute for native Windows execution.

### Baseline evidence (2026-12-29)

- Pinned production Vite build and embedded assets: passed.
- Linux x64 native server and local agent helper: compiled successfully.
- Windows x64 with MinGW-w64 GCC 14 and CGO/FTS5: both executables compiled;
  PE32+ x86-64 checked using `file`, import tables contain only Windows system
  DLLs (`KERNEL32.dll`, `msvcrt.dll`). The launch script is CRLF encoded in the bundle.
- `go test -tags fts5 ./internal/projects ./internal/mcp/server -count=1`: passed.
- Linux full launcher smoke is blocked by the development host restriction on
  UNIX-domain sockets (`supervisor/control.sock`: operation not permitted).
  The narrower `--backend-only` smoke executed the actual compiled server,
  served the embedded UI, created a synthetic workspace, and retained it after
  restart. It does not verify the supervisor or the Windows runtime.
- Wine 10 could not start even a minimal Windows console executable under the
  same host IPC restriction (`wineserver: socket: Operation not permitted`).
  Native Windows smoke testing remains unverified.
- The upstream controlled-mock project lifecycle browser test is pending its
  complete E2E fixture build. No real provider/agent credentials were used.
- The direct backend startup attempted to check upstream Kandev releases. Before
  a public AideWell trial, audit and disable upstream upgrade/publishing behavior;
  derived binaries must not be silently replaced with upstream binaries.

On restricted development hosts, this narrower check is useful without claiming
launcher validation:

```bash
python3 scripts/aidewell/smoke-local-bundle.py dist/aidewell-linux-dev --backend-only
```


## Safety and scope

The launch wrappers isolate AideWell data from the upstream Kandev home and
use `127.0.0.1` by default. Keep developer tokens and caches outside the repository
and bundle. Upstream CI/release definitions remain disabled in this repository;
none of those publisher commands are part of the local build path.

### Product isolation

The portable product uses `~/.aidewell` (Windows: `%USERPROFILE%\.aidewell`).
The legacy internal environment-variable names remain for compatibility.
The portable shortcuts clear inherited database, supervisor PID and service
metadata overrides and set loopback binding. The compiled backend's update
surface is disabled: it does not read upstream update cache, poll GitHub/npm,
change the update channel, or launch a self-update. Native OS service
management is disabled until AideWell has its own service identity. The
inherited Tauri application, remote executor deployment paths, upstream
package installer and release workflows are **not** part of the portable
trial. They need separate product-identity review before use.

An explicit configuration/CLI override can still direct the application at
another directory; do not point it at a Kandev installation.

Verification of portable identity changes: configuration and updates
unit tests passed (including a synthetic Chinese/spaces home containing a
legacy Kandev config and disabled HTTP update endpoints). Launcher tests
passed with the single host-blocked UNIX socket test excluded. Agent Project
and MCP server unit tests passed again. This does not establish native Windows
execution, browser UI behavior or live provider handoff.

The update card component suite also passed (20/20), including the case that
hides inherited update controls when the backend reports updates disabled.

The follow-up actual Linux backend, compiled without a production frontend,
passed the expanded smoke test using the default AideWell home (synthetic
Chinese/spaces path), preserving a legacy Kandev home unchanged, persisting a
workspace across restart, and returning disabled-update state/HTTP 409 for
check, channel and apply requests before and after restart:

```bash
go build -tags fts5 -buildvcs=false -o /path/to/api-bundle/bin/kandev ./cmd/kandev
# From the repository root:
python3 scripts/aidewell/smoke-local-bundle.py /path/to/api-bundle --backend-only --api-only
```

The narrow API-only mode explicitly does not test frontend assets, supervisor,
or Windows. A subsequent full Vite production build on the constrained cloud
host was killed (exit 137); the initial baseline production build had passed.
The audited desktop project lifecycle test requires the generic mock ACP and
HTTP Git fixtures, not the three specialized SSO/delivery/send-now fixtures.
The selection and global-setup suites passed 82 checks. The full lifecycle
browser run remains pending.

### Verified desktop mock project lifecycle

After reducing temporary memory use, a clean-source Linux x64 production
bundle at `c91c2008` built successfully (Vite: 23.42s), and its direct-backend
smoke passed including embedded UI, restart persistence, data-home isolation
and disabled update routes.

The browser test also **passed** with the actual compiled backend and
agentctl, a real Chromium 149 headless shell and the controlled mock ACP
agent. It creates a synthetic provider-backed Git repository, creates an
Agent Project, exercises a worker-creation conflict and retry, waits for the
worker's report, accepts it, and reads the retained report/history in the
browser. One test passed (19.8s overall, test 13.0s). No real model API,
external repository or user data was involved.

For a custom bundle binary, copy the two runtime binaries plus the built
`mock-agent` to a **test-only** directory; the mock must be beside the
launcher (never include it in a user bundle). From `apps/web`:

```bash
KANDEV_E2E_BIN=/absolute/test-only/bin/kandev \
  pnpm exec playwright test --config=e2e/playwright.config.ts \
  --project=chromium --workers=1 --retries=0 \
  e2e/tests/projects/agent-project-lifecycle.spec.ts
```

Use the long `--config` option so audited fixture selection recognizes the
exact spec; unknown options still conservatively require all fixture
artifacts. Build the standard mock-agent and E2E plugin package first.
The follow-up browser run extended this same spec: Request changes through
the manager UI, receive the second generation report from the same worker,
reject an attempted acceptance of the stale first report with HTTP 409,
accept the second report, restart the backend and reopen the history and
report dialog. The recovered history contains exactly one handoff for the
second report ID and generation (22.0s overall, test 16.8s). Focused mock
scenario tests passed. This establishes controlled report/review and revision
recovery; coordinator question/reply, live provider behavior and Windows
runtime remain separate release gates.


### Coordinator question and correlated answer

The desktop regression now exercises a separate project question flow. The
operator starts the primary coordinator conversation via the normal chat
composer, pauses queue auto-run, and creates a mock ACP worker that asks its
coordinator via the real parent-question MCP tool. The worker reaches
`WAITING_FOR_INPUT`, its persisted question is pending, and the primary
coordinator queue has exactly one matching event. Enabling auto-run delivers
the event to the mock coordinator, which answers with the actual worker and
question IDs via `message_agent_project_worker_kandev`. The worker resumes
and submits a report; the test verifies the persisted answered question and
coordinator's successful receipt, then accepts the report in the manager UI.

The combined Chromium spec passed **2/2** (1.5m overall, revision/restart
39.1s, question/reply 38.1s) using the actual Linux production backend,
agentctl and mock ACP. The targeted Go mock/project/MCP-handler tests also
passed, including the new correlated reply fixture. This remains synthetic
model behavior, not validation of real model integration or Windows runtime.

A diagnostic run showed that opening a new secondary coordinator session
while a primary session is still unstarted does not change the delivery
target: questions correctly enter the primary session's queue, not the
secondary session. This test uses the intended primary conversation; the
UI should make that destination explicit for users who open additional
sessions. A cold restart run also needed more time for the report dialog
to hydrate, so the regression waits up to 30 seconds for the actual report
content instead of assuming a five-second load.

### Repository-free project workspace foundation

Scratch mode is an explicit project-level source choice (existing project
records default to repository mode). It does not treat missing repository
configuration as permission to enter a different workspace. The project
service supplies an explicitly empty workspace source list to the coordinator
and each worker, prohibits mixed repository selections, and keeps automatic
worker archive disabled until task output can be preserved safely.

The runtime creates and validates an owned per-task directory under the
configured home, with a context link to the existing project-owned canonical
context directory. The owned directory does not require a Git checkout.
Recovery refuses a missing root, a mismatched ownership marker, an arbitrary
workspace location or a context link to another project. Worker and
coordinator output directories are distinct. The workspace instructions
identify the scratch root and `./context` rather than implying a Git branch.
Linked external folders are not yet supported.

Focused lifecycle and sysprompt tests passed (2.111s and 0.142s respectively),
including independent roots, shared context contents, Chinese/space path
names, reconstruction after restart, and wrong-root / wrong-context refusal.
Focused project tests passed (0.222s). The three focused frontend test files
passed 24/24 tests, including scratch form readiness without loaded repository
inventory. Production frontend build and direct Linux backend/agentctl
build passed. The audited Chromium spec passed **3/3** in 1.3m: repository
report revision/restart (26.2s), correlated worker question (21.7s), and
scratch project creation, coordinator MCP dispatch, review, acceptance,
distinct task roots and shared context, retained synthetic task output and
accepted state after backend restart (21.3s).

The first scratch test run created the project and started its coordinator
but the mock's line-oriented MCP script was not recognized inside the
initial prompt combined with the server task description. The corrected
test starts the coordinator with an ordinary initial prompt, then sends the
script as a subsequent primary-conversation message. A repository-context
unavailable warning from the tracker and Git base capture remains a UX
cleanup item for repo-less sessions. The test's marker files are synthetic
fixture outputs rather than artifacts produced by a real model. Artifact
preservation before archive, native provider behavior, linked folders and
Windows runtime remain separate gates.

### Linked existing local folder projects

A third explicit project source mode, `folder`, stores a canonical absolute
folder path. The user selects an existing directory outside the managed
application home using the path field or the established folder picker. The
project config derives a single folder source named `source` for each task;
the generic task attachment endpoint rejects source changes for local
projects. The local project's primary working directory remains its owned
task root, never the folder itself. Each coordinator/worker sees the same
live directory through `./source` and the same project context through
`./context`; unrelated task output stays separate.

The selected folder is **writable shared source**, not a read-only copy or
a filesystem sandbox. Agents must coordinate overlapping edits. The folder
path is immutable during this first implementation. If it is moved or
missing, restore it at the configured path before resuming; the application
will not automatically substitute a different folder. The runtime verifies
the task's persisted source matches its project configuration, refuses an
existing link to another directory, and can recreate an absent link to the
same existing source. The app's home and its ancestors/descendants cannot
be selected as the source. Autoreview cleanup remains unavailable for local
projects until durable artifacts are preserved.

The final focused runtime, system prompt and project-source tests passed
(1.017s, 0.098s, 0.209s), and project service/legacy schema restore/create
and update tests passed (1.318s). Three frontend test files passed 25/25.
Production frontend build and Linux backend/agentctl builds passed.
The audited real-backend Chromium spec passed **4/4** in 2.5m:
repository report revision/restart (37.4s), correlated question (32.7s),
scratch project workflow (33.1s), and linked folder workflow (33.5s).
The folder regression creates the project in the normal UI, dispatches a
mock worker using the real MCP tool, checks independent task roots and both
context/source links, writes synthetic shared files through the worker's
link, receives the report, rejects a generic attach override with HTTP 409,
accepts in the UI, restarts and verifies persisted configuration and files,
then deletes the test project and verifies both original source files remain.
These are controlled mock and synthetic-file tests, not actual model
performance or Windows-native filesystem/runtime validation. The linked
folder is not yet portable or automatically relinkable on a different host.

### Structured project memory

Project memory uses additive SQLite task-store migrations and immutable
curated revisions, separate from draft notes and accepted report history.
See [initial memory interfaces and boundaries](AIDEWELL-PROJECT-MEMORY.md).

Focused project memory and policy tests passed (0.229s), including denied
unaccepted/foreign report provenance, worker identity denial, current-only
retrieval and revision history, Chinese and mathematical notation, literal
wildcard escaping, stale writes, withdrawal, and fresh service retrieval.
Coordinator MCP catalog tests passed (0.297s), full MCP profile and system
prompt packages passed (0.021s and 0.055s), and selected project-related MCP
handler tests passed (2.756s). The lifecycle/API tests passed 6/6 and memory
tab tests 2/2, including late-response fencing. Production Vite and embedded
assets built successfully (1m56s); the actual Linux backend/agentctl and
controlled mock fixture compiled.

The exact Chromium lifecycle spec passed **4/4** in 2.8m: revision/restart
36.6s, worker question 37.1s, scratch project 35.4s, and linked-folder
project with the added memory flow 49.6s. The latter writes a synthetic
assertion via a real coordinator-scoped MCP call bound to the accepted
report, replaces it through HTTP, rejects a stale write, retrieves the current
assertion through MCP (verified in stored session messages), restarts the
actual backend, searches a short Chinese term in the Memory tab and reveals
the older revision only through history. Accepted report evidence survives
and remains separately queryable. No live provider, Windows native execution,
portable export, or owned artifact content preservation is claimed.

### Bounded preserved report artifacts

The explicit accept option stores small, worker-owned files as atomic
SQLite snapshots with the report; see [artifact limits and ownership](AIDEWELL-PROJECT-ARTIFACTS.md).
Unit tests accept two report revisions containing the same Unicode filename
with different bytes, remove the synthetic worker root, reconstruct the
service, and download both independently. They also verify cross-project
and workspace denial, hash/size corruption detection, rejection of missing
files without partial acceptance, traversal, source/context, link and
size restrictions. The full project package passed (5.514s); selected MCP
server/handler and system prompt tests passed (0.330s/2.755s/0.038s).
Frontend lifecycle, memory and API tests passed 8/8; production Vite and
embedded assets built (1m10s); actual Linux backend and fixtures compiled.

The audited Chromium lifecycle spec passed 4/4 in 2.6m (36.3s revision,
31.5s question, 34.2s scratch, 46.6s folder). The folder scenario now
selects preservation in the normal Reports UI, removes the synthetic
original reported file, restarts the actual backend and downloads exact
snapshot bytes from the History UI, then verifies the existing memory
retrieval and original external source preservation. The report snapshot
is distinct from the worker's writable shared folder. Test outputs are
synthetic; native Windows and live model/provider behavior remain open.
Local automatic cleanup is still disabled, and larger artifact storage
and portable export are not implemented.
