#!/usr/bin/env bash
# Build an AideWell development bundle with same-source Linux SSH helpers.
# The upstream binary names remain in use while the product is being adapted.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
usage() { echo "Usage: $0 {linux-x64|windows-x64} OUTPUT_DIR [--skip-install] [--reuse-web]" >&2; exit 2; }
[[ $# -ge 2 ]] || usage
target="$1"; output="$2"; shift 2
skip_install=0; reuse_web=0
for arg in "$@"; do case "$arg" in --skip-install) skip_install=1 ;; --reuse-web) reuse_web=1 ;; *) usage ;; esac; done
case "$target" in
  linux-x64) goos=linux; exe=""; cc="${AIDEWELL_LINUX_CC:-gcc}" ;;
  windows-x64) goos=windows; exe=.exe; cc="${AIDEWELL_WINDOWS_CC:-x86_64-w64-mingw32-gcc}" ;;
  *) usage ;;
esac
command -v "$cc" >/dev/null || { echo "Missing C compiler: $cc" >&2; exit 1; }
[[ "$(go version)" == "go version go1.26.0 "* ]] || { echo 'Use pinned Go 1.26.0' >&2; exit 1; }
[[ "$(node -v)" == v24.* ]] || { echo 'Use Node 24' >&2; exit 1; }
[[ "$(pnpm -v)" == 9.15.9 ]] || { echo 'Use pinned pnpm 9.15.9' >&2; exit 1; }
[[ ! -e "$output" ]] || { echo "Output already exists: $output" >&2; exit 1; }
parent="$(dirname "$output")"; mkdir -p "$parent"
parent="$(cd "$parent" && pwd)"; output="$parent/$(basename "$output")"
stage="$(mktemp -d "$parent/.aidewell-bundle.XXXXXX")"
cleanup() { if [[ -d "$stage" ]]; then rm -rf -- "$stage"; fi; }
trap cleanup EXIT
if [[ $skip_install == 0 ]]; then
  install_args=(install --frozen-lockfile)
  [[ -z "${AIDEWELL_PNPM_STORE_DIR:-}" ]] || install_args+=(--store-dir "$AIDEWELL_PNPM_STORE_DIR")
  (cd "$root/apps" && pnpm "${install_args[@]}")
fi
if [[ $reuse_web == 0 ]]; then
  make -C "$root" build-web sync-embedded-web
else
  [[ -s "$root/apps/backend/internal/webapp/embedded/generated/index.html" ]] || {
    echo 'No embedded frontend to reuse; first build without --reuse-web.' >&2; exit 1;
  }
fi
version="${AIDEWELL_VERSION:-dev}"
commit="$(git -C "$root" rev-parse HEAD)"
if [[ -n "$(git -C "$root" status --porcelain --untracked-files=normal)" ]]; then commit="$commit-dirty"; fi
built_at="$(git -C "$root" show -s --format=%cI HEAD)"
flags="-s -w -X main.Version=$version -X main.Commit=$commit -X main.BuildTime=$built_at"
mkdir -p "$stage/bin"
(
  cd "$root/apps/backend"
  export GOOS="$goos" GOARCH=amd64 CGO_ENABLED=1 CC="$cc"
  go build -trimpath -buildvcs=false -tags fts5 -ldflags "$flags" -o "$stage/bin/kandev$exe" ./cmd/kandev
  go build -trimpath -buildvcs=false -ldflags "$flags" -o "$stage/bin/agentctl$exe" ./cmd/agentctl
  # SSH resolves helpers by the destination OS/architecture, not the local host.
  # Use the same checked-out source, build identity and upstream static Linux
  # build settings; never silently download a differently versioned Kandev helper.
  for remote_arch in amd64 arm64; do
    GOOS=linux GOARCH="$remote_arch" CGO_ENABLED=0 \
      go build -trimpath -buildvcs=false -ldflags "$flags" \
      -o "$stage/bin/agentctl-linux-$remote_arch" ./cmd/agentctl
  done
)
cp "$root/LICENSE" "$root/UPSTREAM.md" "$stage/"
cp "$root/scripts/aidewell/LOCAL-BUNDLE.md" "$stage/README.md"
cp "$root/docs/AIDEWELL-WINDOWS-TRIAL.md" "$stage/TRIAL-GUIDE.md"
if [[ "$goos" == windows ]]; then
  sed -e 's/\r$//' -e 's/$/\r/' "$root/scripts/aidewell/Start-AideWell.cmd" > "$stage/Start-AideWell.cmd"
  # Optional, reviewed official ACP distribution. Use only the published
  # self-contained bridge and its license; never install its Codex dependency.
  # The alternate launcher requires a host Node.js and Codex on PATH.
  if [[ -n "${AIDEWELL_CODEX_ACP_TGZ:-}" ]]; then
    bridge_sha=47decb2b1871bac53a3605c386e38a056850c010656f56a19e7668ee87f0eb81
    [[ "$(sha256sum "$AIDEWELL_CODEX_ACP_TGZ" | cut -d' ' -f1)" == "$bridge_sha" ]] || {
      echo 'Codex ACP tarball must be the reviewed official 2.16.1 package.' >&2; exit 1;
    }
    mkdir "$stage/local-codex-acp"
    tar -xOf "$AIDEWELL_CODEX_ACP_TGZ" package/dist/index.js > "$stage/local-codex-acp/bridge.mjs"
    tar -xOf "$AIDEWELL_CODEX_ACP_TGZ" package/LICENSE > "$stage/local-codex-acp/LICENSE"
    tar -xOf "$AIDEWELL_CODEX_ACP_TGZ" package/README.md > "$stage/local-codex-acp/README.md"
    tar -xOf "$AIDEWELL_CODEX_ACP_TGZ" package/package.json > "$stage/local-codex-acp/package.json"
    printf 'Source: https://registry.npmjs.org/@agentclientprotocol/codex-acp/-/codex-acp-2.16.1.tgz\nSHA256: %s\n' "$bridge_sha" > "$stage/local-codex-acp/SOURCE.txt"
    sed -e 's/\r$//' -e 's/$/\r/' "$root/scripts/aidewell/codex-acp.cmd" > "$stage/local-codex-acp/codex-acp.cmd"
    sed -e 's/\r$//' -e 's/$/\r/' "$root/scripts/aidewell/Start-AideWell-Local-Codex.cmd" > "$stage/Start-AideWell-Local-Codex.cmd"
    [[ "$(node "$stage/local-codex-acp/bridge.mjs" --version)" == "@agentclientprotocol/codex-acp 2.16.1" ]] || {
      echo 'Unexpected bridge version' >&2; exit 1;
    }
  fi
else
  cp "$root/scripts/aidewell/Start-AideWell.sh" "$stage/"
  chmod +x "$stage/Start-AideWell.sh"
fi
printf 'target=%s\nversion=%s\ncommit=%s\nsource_date=%s\n' "$target" "$version" "$commit" "$built_at" > "$stage/BUILD-INFO.txt"
(cd "$stage" && shopt -s nullglob && sha256sum bin/* README.md TRIAL-GUIDE.md LICENSE UPSTREAM.md BUILD-INFO.txt Start-AideWell*.cmd Start-AideWell*.sh local-codex-acp/* > SHA256SUMS.txt)
# Keep output immutable and distinct from any prior package. Do not include
# user data, developer credentials, caches, or unrelated upstream release files.
mv "$stage" "$output"
trap - EXIT
printf 'Local development bundle: %s\n' "$output"
