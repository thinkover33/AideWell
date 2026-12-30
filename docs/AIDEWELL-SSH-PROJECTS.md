# AideWell remote project execution

SSH is a primary execution boundary, not a shell tool attached to a local
model client. This is the design contract for project-level remote execution.
The existing ordinary-task SSH executor is the foundation; the design below
distinguishes verified Linux SSH project execution from remaining capabilities.

## Runtime and persistence

- The controller stores project knowledge, task identities, reports, accepted
  evidence and dispatch state. The browser is a client of that controller.
- Each remote task execution starts a platform-matched agentctl and selected
  Agent CLI in the destination workspace. Forward the authenticated session
  API over SSH; do not expose the agent controller on a public interface.
- Use the destination's existing Agent login by default. Managed credential
  transfer is explicit and scoped; do not copy controller credentials implicitly.
- A remotely running command can survive controller disconnection. Reconnect
  to the verified original execution and recover journaled output without
  reissuing the prompt. A controller-backed project MCP call is different:
  upstream waits for connectivity within its offline budget, does not queue or
  replay the call, and may cancel the turn. A lost call's outcome can be unknown.
- For unattended coordination while the user's laptop is off, the project
  controller itself must run on an always-on, privately reachable machine.
  Remote process survival alone is not controller availability.

## Incremental implementation

1. **Distribution.** Portable bundles ship same-source Linux amd64 and arm64
   helpers by expected filename and include them in package checksums. Ordinary
   SSH tasks must run and recover against a disposable test destination before
   promoting a trial. Never download an unrelated upstream binary as fallback.
2. **Placement.** Persist allowed execution profiles at project level, default
   coordinator/worker placements and an immutable binding for each admitted
   worker/task/launch intent. Use the existing executor/connection catalogue,
   workspace authorization and identity checks, rather than accepting arbitrary
   SSH endpoints in an Agent prompt. Resolve profile changes only for future
   admissions; retry/reopen must not switch hosts. Existing projects preserve
   their recorded local Worktree binding. Reject unsupported combinations
   prior to creating a task or mutating the destination.
3. **Sources and authority.** Distinguish portable Git identity, unbound scratch
   and live folder identity. A live folder is bound to a specific trusted
   destination and canonical directory, not merely an absolute path. Validate
   on its owning host, including after reconnect. Each Worker gets an independent
   owned task directory. On the same host it can access the authorized live
   folder without copying; on another host its task needs an explicit portable
   source/artifact or must be refused. Do not treat a path that happens to have
   the same spelling on two hosts as the same dataset. Never remove or reclaim
   the original user-owned folder when archiving a project.
4. **Context and evidence.** Keep authoritative project notes and structured
   memory in the controller. Use role-scoped MCP over the verified runtime
   route for access and writes; do not try to symlink a Windows controller path
   on Linux. Expose selected context in the task only when explicitly and
   safely materialized. Accepted report files must be read from the owning
   execution using verified relative paths, bounded bytes and revision identity;
   preserve immutable hashes in the controller. No remote absolute paths as
   local file handles. Dependencies must pin the accepted report and artifact
   versions rather than passing a string path across machines.
5. **Client and usability.** Make SSH a normal project/worker placement option
   where supported. Show actual execution host, CWD, availability, pending/
   blocked/unknown states and source ownership; setup must test the connection
   and explain missing remote CLIs. Support a private remote controller client
   mode without changing the default loopback-only launch.

## Acceptance gates

- Same-source helper architecture and hashes in the Windows package; actual
  Windows-to-Linux test separately from Linux integration and cross-compilation.
- Local Coordinator + remote Linux Worker on a disposable non-Git directory.
  Verify remote execution identity and CWD, actual file write, Worker report,
  acceptance and project memory retrieval. Remove project, confirm original
  directory and sentinel remain. Wrong target/changed identity/missing source
  refuse before mutation; no silent local fallback.
- Two workers on distinct placements with pinned accepted report/artifact
  dependency. No second Worker starts before explicit or automatic successful
  admission based on required predecessor revisions. Restart the controller,
  verify existing placements and records, and reject duplicate dispatch.
- Disconnect during remote-only work; reconnect same execution, journal replay
  once and no second side effect. Separately disconnect during a project MCP
  call with a shortened test budget; verify waiting/timeout and no silent
  replay or duplicate report. Test always-on Linux control plane scheduling
  separately with the client closed.
- Preserve SSH host fingerprint checks, bastion route, cleanup identity, secret
  handling and existing local Project regression. Real compatible Codex
  execution on Windows/Linux is a separate gate from controlled mock ACP.

### Worker placement admission seam

Project configuration can carry `worker_executor_profile_ids` (additional
operator-approved profiles, distinct from the project default). The direct
Worker and dependent-launch APIs accept an optional `executor_profile_id`;
when omitted, use the project default, or the bound SSH source executor for
remote-folder projects. The server resolves the actual
profile through the authenticated executor catalogue before creating or
queueing a worker. A newly created worker stores the chosen profile in
protected task metadata atomically with its task row. Subsequent session
launches use the pinned profile, not a changed project default or a
caller-supplied executor hint. Removing a profile from the allowlist blocks
new admissions and queued dispatches without migrating existing workers.

The first verified SSH project slice supports independent repository-free
Scratch Workers on Linux, with a local coordinator. A separate `remote_folder`
mode binds an existing Linux folder and its selected Worker executor. An SSH
profile is admitted only when explicitly included in the project allowlist
and configured with a managed connection ID and tested route stamp. Both
are pinned in the admitted worker task; the runtime checks the matching
saved session executor and route atomically before remote side effects.
Workers use a verified task-owned directory and read project notes and
accepted memory through scoped MCP instead of mounting controller paths.
Remote artifact preservation is explicitly rejected until an authenticated
remote artifact reader is available. Existing local folders and Git modes
cannot select SSH placements in this slice. A legacy local worker without
a pin uses its retained session identity when available; it cannot silently
start on a remote execution profile.

The source fixture `agent-project-ssh-scratch.spec.ts` is opt-in: run on Linux
with OpenSSH, `AIDEWELL_E2E_SSH_HELPER` set to a same-source executable Linux
agentctl, and `AIDEWELL_E2E_SSH_MOCK_AGENT` set to the test mock CLI. Do not
treat the UI, cross-build or ordinary SSH tests as proof of project-level
remote execution. The real controller + remote Worker integration passed on
Linux with controlled mock ACP, covering scoped memory retrieval, reporting,
remote directory identity and controller restart. Native Windows and real
model-provider validation remain separate gates.

### Existing remote folder workflow

Create an Agent Project with **Existing remote folder (SSH)**, select a
previously tested Linux SSH profile and enter the existing absolute remote
path. A read-only probe pins that exact managed route and directory device/inode
without creating files. The local Coordinator delegates all source work to
Workers on the bound SSH profile, which defaults automatically. Each Worker
gets an owned remote task root with `./source` linking the verified live
folder. The original files are changed directly by assigned work, not by
implicit source copying. The path is also granted to the remote ACP session as
an additional directory. Controller-local context stays local; Worker knowledge
is available through role-scoped MCP. A missing/replaced/redirected source or
changed route is rejected rather than silently repaired or moved. Archive and
delete must preserve the user-owned original. Remote artifact byte preservation,
explicit relinking and remote Git worktree support remain next
steps.

Verified using real OpenSSH and the actual backend: all three loopback lifecycle
tests passed, including original source replacement rejection and recovery;
Chromium Scratch and remote-folder delegation tests passed 2/2, original local
Agent Project lifecycle regression passed 4/4. The remote-folder browser case
creates the project in the UI, writes a synthetic file to the live source, reads
Chinese project memory via MCP, receives a report, restarts the backend and
deletes the project while preserving original and generated source files.


### Independent Coordinator placement

Scratch and existing remote-folder projects can select a previously tested
SSH profile for their Coordinator independently of Worker placement. The
Coordinator profile and managed route are pinned at project creation. Its
remote task root has neither controller-local context mounts nor a live source
link, even when the source is on that same host. It reads and writes project
notes and revisioned memory through role-scoped MCP and delegates source work
to Workers. Scratch Workers can run locally or on approved SSH profiles;
remote-folder Workers remain bound to the verified live source host.

The real OpenSSH / backend / Chromium fixture now passes all four combinations
of local or SSH Coordinator and Scratch or remote-folder project. The SSH
Scratch case writes canonical notes and Chinese memory, delegates a local
Worker and a remote Worker, and observes their reports; the SSH remote-folder
case verifies the separate Coordinator root, live Worker source write, report,
restart and source retention on deletion. The original four local browser
lifecycle cases also pass. This is controlled mock ACP validation, not a
claim of native Windows or real-model provider execution.

### Native role prompt and private controller connection

The agentctl derives stable AideWell Coordinator or Worker role instructions
from its backend-owned typed MCP profile, never from task text, retrieved
memory, or arbitrary paths. ACP providers advertising the systemPrompt
capability receive the instructions in append mode at new/load/resume/reset,
preserving their own defaults. Other providers continue to receive existing
project kickoff guidance. This is distinct from actual authorization, which
is enforced by the server. Controlled protocol tests verify append mode,
legacy fallback and restore-to-load fallback. The real four-combination SSH
browser fixture additionally checks the role and append mode observed by the
actual remote mock ACP peers in their assigned task roots.

The optional Linux controller workflow uses the existing loopback-only
headless launcher in a persistent terminal and a private host-key-verified
SSH local forward from the client. A loopback OpenSSH integration test connects
to the project API through the forward, closes it, updates project memory on
the controller and reconnects to read the same project's new memory. This
verifies private client reconnect without a backend restart, not automatic job
scheduling or native Windows execution. See the trial guide for commands.
