"""Exercise Unix desktop launch, activation and fresh browser tickets without opening windows."""
import http.cookiejar
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import urllib.parse
import urllib.request


def run(binary, root):
    urls = root / "desktop-requests"
    urls.touch(mode=0o600)
    program = root / ("open" if sys.platform == "darwin" else "xdg-open")
    program.write_text("#!/bin/sh\n[ \"$#\" = 1 ] || exit 2\nprintf '%s\\n' \"$1\" >> \"$MULTISTREAM_REQUESTS\"\n")
    program.chmod(0o700)
    environment = dict(os.environ, PATH=str(root) + os.pathsep + os.environ["PATH"],
        MULTISTREAM_REQUESTS=str(urls), XDG_CONFIG_HOME=str(root/"config"),
        HOME=str(root), DISPLAY=":test")
    proc = subprocess.Popen([binary], env=environment, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL)

    def ticket(index):
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline and proc.poll() is None:
            lines = urls.read_text().splitlines()
            if len(lines)>index:
                parsed = urllib.parse.urlsplit(lines[index])
                if parsed.hostname!="127.0.0.1":
                    raise RuntimeError("Expected a loopback console URL")
                return "http://" + parsed.netloc, urllib.parse.parse_qs(parsed.fragment)["token"][0]
            time.sleep(0.05)
        raise RuntimeError("The platform desktop handler did not receive a console ticket")

    def connect(origin, token, finish=False):
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}),
            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        def api(path, data=None, csrf=""):
            req = urllib.request.Request(origin+path, data=None if data is None else json.dumps(data).encode(),
                headers={"Origin": origin, "Content-Type":"application/json", "X-CSRF-Token":csrf})
            with opener.open(req, timeout=5) as response:
                return json.load(response)
        csrf = api("/api/bootstrap", {"token":token})["csrf"]
        if api("/api/status")["input"]["state"]!="IDLE":
            raise RuntimeError("Unexpected desktop session state")
        if finish:
            api("/api/exit", {}, csrf)

    try:
        origin, first = ticket(0)
        connect(origin, first)
        subprocess.run([binary], check=True, env=environment, stdin=subprocess.DEVNULL,
                       stdout=subprocess.DEVNULL, timeout=6)
        location, second = ticket(1)
        if location != origin or second == first:
            raise RuntimeError("Second launch did not activate the original process with a fresh ticket")
        connect(location, second, finish=True)
        if proc.wait(timeout=10)!=0:
            raise RuntimeError("Unexpected desktop exit status")
        print("Desktop handler received both one-time links and reopened the running instance.")
    finally:
        if proc.poll() is None:
            proc.kill()
        proc.wait()


if __name__ == "__main__":
    if sys.platform not in ("linux","darwin") or len(sys.argv)!=2:
        raise SystemExit("Usage on Linux/macOS: python3 scripts/desktop_launch.py PATH_TO_BINARY")
    with tempfile.TemporaryDirectory() as dirname:
        run(Path(sys.argv[1]).resolve(), Path(dirname))
