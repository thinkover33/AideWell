#!/usr/bin/env python3
"""Verify the local Linux bundle via its public launcher and HTTP API.

A disposable data home is used, with no real projects or model credentials.
This is not a Windows-native or full agent delegation test.
"""
import argparse
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request


def request(base, path, method="GET", data=None):
    headers = {"Accept": "text/html" if path == "/" else "application/json"}
    payload = json.dumps(data).encode() if data is not None else None
    if payload is not None:
        headers["Content-Type"] = "application/json"
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    with opener.open(urllib.request.Request(base + path, data=payload, method=method, headers=headers), timeout=5) as reply:
        raw = reply.read()
        return raw.decode() if path == "/" else json.loads(raw)


def free_port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def start(bundle, data, logfile, port, backend_only):
    env = {"PATH": os.environ.get("PATH", os.defpath), "HOME": str(data / "研究 home"),
           "XDG_DATA_HOME": str(data / "data"), "XDG_CONFIG_HOME": str(data / "config"),
           "XDG_CACHE_HOME": str(data / "cache"), "TMPDIR": str(data / "tmp"),
           "LANG": "C.UTF-8", "KANDEV_AUTH_REQUIRED": "false",
           "KANDEV_FEATURES_AGENT_PROJECTS": "true"}
    for key in ("HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "TMPDIR"):
        Path(env[key]).mkdir(parents=True, exist_ok=True)
    if backend_only:
        # A deliberately narrower integration check: the normal launcher uses
        # a UNIX supervisor socket, unavailable in some restricted test hosts.
        env.update(KANDEV_SERVER_HOST="127.0.0.1", KANDEV_SERVER_PORT=str(port))
        argv = [str(bundle / "bin" / "kandev"), "__backend"]
    else:
        argv = [str(bundle / "Start-AideWell.sh"), "--headless", "--port", str(port)]
    with logfile.open("w") as log:
        return subprocess.Popen(argv, cwd=bundle, env=env, stdout=log, stderr=subprocess.STDOUT)


def ready(base, proc, deadline=90):
    for _ in range(deadline * 2):
        if proc.poll() is not None:
            raise RuntimeError(f"launcher exited with code {proc.returncode}")
        try:
            health = request(base, "/health")
            readiness = request(base, "/ready")
            if health.get("status") == "ok":
                return readiness
        except (OSError, ValueError, urllib.error.URLError):
            pass
        time.sleep(0.5)
    raise TimeoutError("server did not become ready")


def stop(proc):
    if proc.poll() is None:
        proc.terminate()
        try:
            proc.wait(timeout=15)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait(timeout=5)
            raise RuntimeError("launcher failed to terminate gracefully")


def check_updates_disabled(base):
    state = request(base, "/api/v1/system/updates")
    assert state["disabled_reason"], "upstream updater not disabled"
    assert not state["update_available"] and not state["channel_editable"]
    assert not state["apply_supported"] and not state["latest_url"]
    for path, method, payload in (
        ("/api/v1/system/updates/check", "POST", {}),
        ("/api/v1/system/updates/channel", "PATCH", {"channel": "nightly"}),
        ("/api/v1/system/updates/apply", "POST", {"confirm": "UPDATE", "target_version": "999.0.0"}),
    ):
        try:
            request(base, path, method, payload)
        except urllib.error.HTTPError as exc:
            assert exc.code == 409, f"{path}: expected 409, got {exc.code}"
        else:
            raise AssertionError(f"{path} unexpectedly succeeded")


def run(bundle, data, backend_only, api_only=False):
    port = free_port()
    base = f"http://127.0.0.1:{port}"
    proc = None
    legacy = data / "研究 home" / ".kandev"
    legacy.mkdir(parents=True)
    marker = legacy / "config.yaml"
    marker.write_text("# synthetic legacy installation\n", encoding="utf-8")
    original = marker.read_bytes()
    try:
        proc = start(bundle, data, data / "first.log", port, backend_only)
        ready(base, proc)
        if not api_only:
            assert "<script" in request(base, "/"), "embedded frontend missing"
        check_updates_disabled(base)
        workspace = request(base, "/api/v1/workspaces", "POST", {"name": "Synthetic restart test"})
        wid = workspace["id"]
        assert any(w["id"] == wid for w in request(base, "/api/v1/workspaces")["workspaces"])
        stop(proc)
        proc = start(bundle, data, data / "restart.log", port, backend_only)
        ready(base, proc)
        assert any(w["id"] == wid for w in request(base, "/api/v1/workspaces")["workspaces"]), "workspace lost on restart"
        check_updates_disabled(base)
        assert marker.read_bytes() == original and list(legacy.iterdir()) == [marker], "legacy home modified"
        assert (data / "研究 home" / ".aidewell" / "data" / "kandev.db").is_file(), "AideWell data not isolated"
        print("PASS (" + ("direct backend; not launcher" if backend_only else "launcher") + "): health, readiness, " + ("API only; no embedded UI check" if api_only else "embedded UI") + ", workspace restart, disabled updates, legacy-home isolation")
    finally:
        if proc is not None:
            stop(proc)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("bundle", type=Path)
    parser.add_argument("--evidence-dir", type=Path, help="empty directory to retain disposable test logs")
    parser.add_argument("--backend-only", action="store_true", help="direct backend integration test, does not verify launcher")
    parser.add_argument("--api-only", action="store_true", help="skip embedded UI assertion for a backend-only build; requires --backend-only")
    args = parser.parse_args()
    if args.api_only and not args.backend_only:
        parser.error("--api-only requires --backend-only")
    bundle = args.bundle.resolve()
    if args.evidence_dir:
        data = args.evidence_dir.resolve()
        data.mkdir(parents=True, exist_ok=False)
        run(bundle, data, args.backend_only, args.api_only)
    else:
        with tempfile.TemporaryDirectory(prefix="aidewell-smoke-") as tmp:
            run(bundle, Path(tmp), args.backend_only, args.api_only)


if __name__ == "__main__":
    main()
