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
