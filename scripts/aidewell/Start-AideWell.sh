#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export KANDEV_HOME_DIR="$HOME/.aidewell"
unset KANDEV_DATABASE_PATH KANDEV_BACKEND_PID_FILE KANDEV_SERVICE_METADATA
export KANDEV_SERVER_HOST=127.0.0.1
exec "$root/bin/kandev" start "$@"
