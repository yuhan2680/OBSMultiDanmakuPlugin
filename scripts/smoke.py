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


def exercise(exe, folder, startup_only=False, live_check=False):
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
    flags = ["-no-browser", "-ui-port", "0"]
    if live_check:
        flags.append("-live-check")
        env.update(TEMP=str(folder), TMPDIR=str(folder), TMP=str(folder))
    with subprocess.Popen([copied, *flags], cwd=folder, env=env,
                          stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT) as app:
        encoder = None
        csrf = ""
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
            if live_check:
                assert cfg["sessionOnly"]
                assert request("/api/status")["liveCheck"]["schema"] == "multistream.live-check/v1"
                cfg["sessionOnly"] = False  # the server enforces memory-only even with an outdated UI
                cfg["targets"][0]["label"] = "fixture-private-label"
                cfg["targets"][0]["secrets"] = {"streamKey": "fixture-private-key"}
                mark = {"key": "visibility", "checked": True}
                assert request("/api/live-check/mark", "POST", mark)["operatorChecks"]["visibility"]
                assert not config_home.exists()
            cfg["port"] = port
            request("/api/config", "PUT", cfg)
            key = request("/api/ingest/rotate", "POST", {"sessionOnly": not live_check})["key"]
            request("/api/session/start", "POST", {})
            get_input = lambda: request("/api/status")["input"]
            assert get_input()["state"] == "LISTENING"
            media = {}
            if startup_only:
                with socket.create_connection(("127.0.0.1", port), timeout=2):
                    pass
            else:
                fixture = Path(__file__).resolve().parents[1] / "internal/media/testdata/avc-aac.flv"
                if live_check:
                    fixture = Path(__file__).resolve().parents[1] / "docs/media/sync.mp4"
                encoder = subprocess.Popen([ffmpeg, "-nostdin", "-loglevel", "error", "-re",
                    "-stream_loop", "-1", "-i", str(fixture), "-t", "5", "-c", "copy",
                    "-f", "flv", f"rtmp://127.0.0.1:{port}/live/{key}"],
                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                receiving = wait_for(get_input, lambda s: s["state"] == "RECEIVING" and s["bitrate"] > 0)
                assert encoder.wait(timeout=10) == 0
                wait_for(get_input, lambda s: s["state"] == "WAITING_FOR_INPUT")
                media = {"codec": receiving["codec"], "observed_input_bps": receiving["bitrate"]}
            if live_check:
                # Leave the RTMP listener armed. The explicit Exit must release it.
                settings, = folder.glob("multistream-live-check-*/session-*/settings.json")
                raw = settings.read_text(encoding="utf-8")
                assert key not in raw and "fixture-private-key" not in raw
                assert all(v.startswith("ram-") for v in json.loads(raw)["credentialRefs"].values())
                assert request("/api/config")["sessionOnly"]
            else:
                request("/api/session/stop", "POST", {})
                assert get_input()["state"] == "IDLE"
                settings = config_home / "OBSMultiDanmakuPlugin/instances" / str(url.port) / "settings.json"
                assert key not in settings.read_text(encoding="utf-8")
            closing = time.monotonic()
            request("/api/exit", "POST", {})
            assert app.wait(timeout=10) == 0
            shutdown = time.monotonic() - closing
            if live_check:
                assert not config_home.exists() and not settings.exists()
                report, = folder.glob("multistream-check-*.json")
                raw = report.read_text(encoding="utf-8")
                assert not any(v in raw for v in (key, token, csrf, "fixture-private", "rtmp://", "127.0.0.1"))
                data = json.loads(raw)
                assert data["operatorChecks"]["visibility"]
                assert data["exit"]["withinLocalBudget"] and data["exit"]["mediaPortsReleased"] == 1
                assert data["exit"]["callbackPortsChecked"] == data["exit"]["callbackPortsReleased"] == 0
                assert data["threeOutputs"]["totalMs"] == data["threeOfficialChats"]["totalMs"] == 0
                companion = report.with_suffix(".html").read_text(encoding="utf-8")
                assert "本机退出检查" in companion and "人工确认 1 / 17" in companion
                assert "尚未记录到完整的三路连接" in companion and "已在 10 秒内退出" in companion
                assert not any(v in companion for v in (key, token, csrf, "fixture-private", "rtmp://", "127.0.0.1", "<script", "<iframe"))
                # Deliberately missing inputs produce a real incomplete
                # comparison, even on a clean VM without media components.
                missing = [f"fixture-private-{i}.mp4" for i in range(4)]
                batch = subprocess.run([copied, "-sync-check", "-players", "-json", *missing],
                                       cwd=folder, env=env, capture_output=True, timeout=15)
                assert batch.returncode != 0 and json.loads(batch.stdout)["schema"] == "multistream.player-check/v1"
                pair = folder / "fixture-private-players.json"
                pair.write_bytes(batch.stdout)
                subprocess.run([copied, "-review", report, pair], cwd=folder, env=env,
                               capture_output=True, check=True, timeout=15)
                review, = folder.glob("multistream-review-*.html")
                page = review.read_text(encoding="utf-8")
                assert "录屏与人工观察" in page and "0 / 4" in page and "人工确认 1 / 17" in page
                assert "单独的录屏无法确认同播" in page
                assert not any(v in page for v in (key, token, csrf, "fixture-private", "<script", "127.0.0.1"))
                assert report.read_text(encoding="utf-8") == raw and pair.read_bytes() == batch.stdout
                media["live_check"] = data["exit"]
            return {"sha256": hashlib.sha256(copied.read_bytes()).hexdigest(),
                    "bytes": copied.stat().st_size, "startup_seconds": round(cold, 3),
                    **media,
                    "shutdown_seconds": round(shutdown, 3)}
        finally:
            if encoder and encoder.poll() is None:
                encoder.kill()
                encoder.wait()
            if live_check and csrf and app.poll() is None:
                try:
                    request("/api/exit", "POST", {})
                    app.wait(timeout=10)
                except (OSError, subprocess.TimeoutExpired):
                    pass
            if app.poll() is None:
                app.kill()
                app.wait()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("exe", type=Path, default=Path("dist/multistream.exe"), nargs="?")
    parser.add_argument("--live-check", action="store_true", help="Verify an isolated session and its exit report")
    parser.add_argument("--startup-only", action="store_true",
                        help="Verify the standalone console, RTMP listener and exit without a test encoder")
    args = parser.parse_args()
    temp = tempfile.TemporaryDirectory()
    try:
        result = exercise(args.exe.resolve(), Path(temp.name), args.startup_only, args.live_check)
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
