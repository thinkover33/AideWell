# AideWell local development bundle

This is a **development build**, not an AideWell trial release. It uses the
Kandev-derived server and its embedded web UI. Existing UI and executable names
may say Kandev. Only the local host runtime and its matching agent helper are
bundled; remote execution helpers, third-party agent CLIs, and model access are
not included.

On Windows x64, unzip to a directory you own and run `Start-AideWell.cmd`.
On Linux x64, run `./Start-AideWell.sh`. The launcher prints the local URL and
opens the browser unless `--headless` is passed. Keep the process running while
using the app, and shut it down with Ctrl+C.

Both wrappers bind only to loopback (`127.0.0.1`) and use a separate AideWell data
location; they do not change an existing Kandev database. Windows data is stored
under `%LOCALAPPDATA%\AideWell`, Linux under
`${XDG_DATA_HOME:-$HOME/.local/share}/aidewell`. The bundle is unsigned; only use
artifacts from a trusted source and verify the provided checksum before running.

The source and license are available at https://github.com/thinkover33/AideWell.
See `BUILD-INFO.txt`, `LICENSE` and `UPSTREAM.md` for the build identity and
provenance.
