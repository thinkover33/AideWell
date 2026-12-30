# AideWell local development bundle

This is a **portable development/preview build**, not a signed installer or a claim of native Windows runtime validation. It uses the
Kandev-derived server and its embedded web UI. Legacy executable and protocol names
remain Kandev for compatibility; user-facing product copy is AideWell. The bundle includes the local host runtime
and same-source static Linux x64 and ARM64 agentctl helpers for SSH execution.
Third-party agent CLIs and model access are not included. Configure SSH access,
verify the host key and install/authenticate the selected agent on the destination.
SSH executors use the included helper. Scratch and existing remote-folder Agent
Projects can independently place their Coordinator and Workers on approved Linux
SSH executors. Remote Git sources and remote artifact byte preservation are not
yet supported.

On Windows x64, unzip to a directory you own and run `Start-AideWell.cmd`.
On Linux x64, run `./Start-AideWell.sh`. The launcher prints the local URL and
opens the browser unless `--headless` is passed. Keep the process running while
using the app, and shut it down with Ctrl+C.

For an optional always-on Linux controller, run the Linux x64 bundle's
launcher with `--headless --port 3000` inside a persistent terminal session
(e.g. tmux). From Windows PowerShell, use a private SSH local forward:

```powershell
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:3001:127.0.0.1:3000 user@linux-host
```

Open http://127.0.0.1:3001 in the Windows browser. Verify the SSH host key;
keep the tunnel private and do not expose the controller publicly. Close the
tunnel when finished: the Linux controller continues to run independently of
the Windows client. Reconnect the same tunnel to see the same project data.
Controller availability does not imply automatic scheduling of queued work.
Linux controller state is separate from a Windows-local database.

Both wrappers bind only to loopback (`127.0.0.1`) and use a separate AideWell data
location; they do not change an existing Kandev database. Windows data is stored
under `%USERPROFILE%\.aidewell`, Linux under `$HOME/.aidewell`. The bundle is unsigned; only use
artifacts from a trusted source and verify the provided checksum before running.

The source and license are available at https://github.com/thinkover33/AideWell.
See `TRIAL-GUIDE.md` for an introductory workflow in Chinese, `BUILD-INFO.txt` for build identity, `SHA256SUMS.txt` for file integrity, and `LICENSE` and `UPSTREAM.md` for provenance. The archive checksum must be obtained separately from the trusted distribution source.

Optional Windows local-Codex route: set `AIDEWELL_CODEX_ACP_TGZ` to the original official `@agentclientprotocol/codex-acp@2.16.1` npm tarball (SHA256 pinned in the build script). The build verifies it and includes the published bridge, license, manifest and provenance, without running npm install. Launch via `Start-AideWell-Local-Codex.cmd` with Node.js and a compatible Codex CLI installed. The regular launcher and remote managed runtime remain unchanged.
