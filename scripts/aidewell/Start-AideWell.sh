#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export KANDEV_HOME_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/aidewell"
export KANDEV_SERVER_HOST=127.0.0.1
exec "$root/bin/kandev" start "$@"
