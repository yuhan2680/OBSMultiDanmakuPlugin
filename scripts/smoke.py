"""Exercise the single Windows executable with an isolated profile and test encoder."""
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


def exercise(exe, folder):
    ffmpeg = shutil.which("ffmpeg")
    if not ffmpeg:
        raise RuntimeError("Install FFmpeg on the development machine to run this test")
    copied = folder / "multistream.exe"
    shutil.copyfile(exe, copied)
    env = dict(os.environ, APPDATA=str(folder / "profile"),
               PATH=str(Path(os.environ["SystemRoot"]) / "System32"))
    started = time.monotonic()
    with subprocess.Popen([copied, "-no-browser"], cwd=folder, env=env,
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
            fixture = Path(__file__).resolve().parents[1] / "internal/media/testdata/avc-aac.flv"
            encoder = subprocess.Popen([ffmpeg, "-nostdin", "-loglevel", "error", "-re",
                "-stream_loop", "-1", "-i", str(fixture), "-t", "5", "-c", "copy",
                "-f", "flv", f"rtmp://127.0.0.1:{port}/live/{key}"],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            receiving = wait_for(get_input, lambda s: s["state"] == "RECEIVING" and s["bitrate"] > 0)
            assert encoder.wait(timeout=10) == 0
            wait_for(get_input, lambda s: s["state"] == "WAITING_FOR_INPUT")
            request("/api/session/stop", "POST", {})
            assert get_input()["state"] == "IDLE"
            assert key not in (folder / "profile/OBSMultiDanmakuPlugin/settings.json").read_text()
            closing = time.monotonic()
            request("/api/exit", "POST", {})
            assert app.wait(timeout=10) == 0
            return {"sha256": hashlib.sha256(copied.read_bytes()).hexdigest(),
                    "bytes": copied.stat().st_size, "startup_seconds": round(cold, 3),
                    "codec": receiving["codec"], "observed_input_bps": receiving["bitrate"],
                    "shutdown_seconds": round(time.monotonic() - closing, 3)}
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
    with tempfile.TemporaryDirectory() as temp:
        print(json.dumps(exercise(parser.parse_args().exe.resolve(), Path(temp)), indent=2))
