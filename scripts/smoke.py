"""Exercise a standalone executable with an isolated profile and test encoder."""
import argparse
import hashlib
import http.cookiejar
import json
import os
from pathlib import Path
import queue
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.parse
import urllib.request


def wait_for(read, predicate, seconds=8):
    until = time.monotonic() + seconds
    while time.monotonic() < until:
        value = read()
        if predicate(value):
            return value
        time.sleep(0.1)
    raise RuntimeError("Timed out waiting for expected state")


def exercise(exe, folder, startup_only=False):
    ffmpeg = None if startup_only else shutil.which("ffmpeg")
    if not startup_only and not ffmpeg:
        raise RuntimeError("Install FFmpeg on the development machine to run this test")
    copied = folder / "multistream.exe"
    shutil.copy2(exe, copied)
    env = dict(os.environ)
    config_home = folder / "profile"
    if os.name == "nt":
        env.update(APPDATA=str(config_home), PATH=str(Path(os.environ["SystemRoot"]) / "System32"))
    else:
        env.update(HOME=str(folder), XDG_CONFIG_HOME=str(config_home), PATH="/usr/bin:/bin")
        if sys.platform == "darwin":
            config_home = folder / "Library" / "Application Support"
    started = time.monotonic()
    with subprocess.Popen([copied, "-no-browser", "-ui-port", "0"], cwd=folder, env=env,
                          stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT) as app:
        encoder = None
        try:
            links = queue.Queue()

            def capture():
                for raw in app.stdout:
                    if raw.startswith(b"http://127.0.0.1:"):
                        links.put(raw.decode("ascii").strip())

            threading.Thread(target=capture, daemon=True).start()
            url = urllib.parse.urlsplit(links.get(timeout=10))
            origin = "http://" + url.netloc
            browser = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
            csrf = ""

            def request(path, method="GET", payload=None):
                req = urllib.request.Request(origin + path, method=method,
                    data=None if payload is None else json.dumps(payload).encode(),
                    headers={"Origin": origin, "Content-Type": "application/json", "X-CSRF-Token": csrf})
                with browser.open(req, timeout=8) as resp:
                    return json.load(resp)

            token = urllib.parse.parse_qs(url.fragment)["token"][0]
            csrf = request("/api/bootstrap", "POST", {"token": token})["csrf"]
            assert request("/api/status")["input"]["state"] == "IDLE"
            cold = time.monotonic() - started
            with socket.socket() as probe:
                probe.bind(("127.0.0.1", 0))
                port = probe.getsockname()[1]
            cfg = request("/api/config")
            cfg["port"] = port
            request("/api/config", "PUT", cfg)
            key = request("/api/ingest/rotate", "POST", {"sessionOnly": True})["key"]
            request("/api/session/start", "POST", {})
            get_input = lambda: request("/api/status")["input"]
            assert get_input()["state"] == "LISTENING"
            media = {}
            if startup_only:
                with socket.create_connection(("127.0.0.1", port), timeout=2):
                    pass
            else:
                fixture = Path(__file__).resolve().parents[1] / "internal/media/testdata/avc-aac.flv"
                encoder = subprocess.Popen([ffmpeg, "-nostdin", "-loglevel", "error", "-re",
                    "-stream_loop", "-1", "-i", str(fixture), "-t", "5", "-c", "copy",
                    "-f", "flv", f"rtmp://127.0.0.1:{port}/live/{key}"],
                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                receiving = wait_for(get_input, lambda s: s["state"] == "RECEIVING" and s["bitrate"] > 0)
                assert encoder.wait(timeout=10) == 0
                wait_for(get_input, lambda s: s["state"] == "WAITING_FOR_INPUT")
                media = {"codec": receiving["codec"], "observed_input_bps": receiving["bitrate"]}
            request("/api/session/stop", "POST", {})
            assert get_input()["state"] == "IDLE"
            settings = config_home / "OBSMultiDanmakuPlugin/instances" / str(url.port) / "settings.json"
            assert key not in settings.read_text(encoding="utf-8")
            closing = time.monotonic()
            request("/api/exit", "POST", {})
            assert app.wait(timeout=10) == 0
            shutdown = time.monotonic() - closing
            return {"sha256": hashlib.sha256(copied.read_bytes()).hexdigest(),
                    "bytes": copied.stat().st_size, "startup_seconds": round(cold, 3),
                    **media,
                    "shutdown_seconds": round(shutdown, 3)}
        finally:
            if encoder and encoder.poll() is None:
                encoder.kill()
                encoder.wait()
            if app.poll() is None:
                app.kill()
                app.wait()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("exe", type=Path, default=Path("dist/multistream.exe"), nargs="?")
    parser.add_argument("--startup-only", action="store_true",
                        help="Verify the standalone console, RTMP listener and exit without a test encoder")
    args = parser.parse_args()
    temp = tempfile.TemporaryDirectory()
    try:
        result = exercise(args.exe.resolve(), Path(temp.name), args.startup_only)
    finally:
        # The Windows ARM x64 emulator can briefly retain the exited image.
        deadline = time.monotonic() + 15
        while True:
            try:
                temp.cleanup()
                break
            except PermissionError:
                if os.name != "nt" or time.monotonic() >= deadline:
                    raise
                time.sleep(0.2)
    print(json.dumps(result, indent=2))
