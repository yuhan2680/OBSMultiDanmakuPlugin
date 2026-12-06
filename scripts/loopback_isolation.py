"""Verify the real console and RTMP listener across two isolated Linux networks."""
import argparse
import contextlib
import errno
import http.cookiejar
import inspect
import ipaddress
import json
import os
from pathlib import Path
import queue
import secrets
import socket
import subprocess
import sys
import tempfile
import threading
import urllib.parse
import urllib.request


APP_IP = "192.0.2.1"
PEER_IP = "192.0.2.2"


def line_with_deadline(stream, accept, timeout=12):
    result = queue.Queue()

    def consume():
        for line in stream:
            if accept(line):
                result.put(line.strip())
                return
        result.put(None)

    threading.Thread(target=consume, daemon=True).start()
    line = result.get(timeout=timeout)
    if line is None:
        raise RuntimeError("Process exited before its readiness signal")
    return line


def host(binary, interface=APP_IP):
    # Executed without root in the application namespace. The session key and
    # cookie stay here. The outer coordinator receives only numeric ports.
    with tempfile.TemporaryDirectory() as settings, contextlib.ExitStack() as sockets:
        env = dict(os.environ, XDG_CONFIG_HOME=settings, TMPDIR=settings, APPDATA=settings)
        app = subprocess.Popen([binary, "-no-browser", "-ui-port", "0"], stdin=subprocess.DEVNULL, env=env,
                               stdout=subprocess.PIPE, text=True, encoding="utf-8")
        try:
            link = line_with_deadline(app.stdout, lambda s: s.startswith("http://127.0.0.1:"))
            url = urllib.parse.urlsplit(link)
            origin = "http://" + url.netloc
            browser = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
            csrf = ""

            def request(path, method="GET", data=None):
                req = urllib.request.Request(origin + path, method=method,
                    data=None if data is None else json.dumps(data).encode(),
                    headers={"Origin": origin, "Content-Type": "application/json", "X-CSRF-Token": csrf})
                with browser.open(req, timeout=5) as response:
                    return json.load(response)

            csrf = request("/api/bootstrap", "POST",
                {"token": urllib.parse.parse_qs(url.fragment)["token"][0]})["csrf"]
            config = request("/api/config")
            with socket.socket() as ephemeral:
                ephemeral.bind(("127.0.0.1",0))
                config["port"] = ephemeral.getsockname()[1]
            request("/api/config","PUT",config)
            request("/api/ingest/rotate", "POST", {"sessionOnly": True})
            request("/api/session/start", "POST", {})
            if request("/api/status")["input"]["state"] != "LISTENING":
                raise RuntimeError("RTMP listener was not ready")
            with socket.create_connection(("127.0.0.1", config["port"]), timeout=3):
                pass
            # Independent local addresses may receive the same ephemeral port.
            # Ensure the reachability control cannot answer either target test.
            for _ in range(8):
                control = sockets.enter_context(socket.socket())
                control.bind((interface, 0))
                if control.getsockname()[1] not in (url.port,config["port"]):
                    break
            else:
                raise RuntimeError("Could not allocate a distinct reachability port")
            control.listen(1)
            print(json.dumps([url.port, config["port"], control.getsockname()[1]]), flush=True)
            # The peer first proves that this namespace is reachable.
            control.settimeout(12)
            with control.accept()[0] as conn:
                conn.sendall(b"reachable\n")
            if sys.stdin.readline().strip() != "finish":
                raise RuntimeError("Coordinator stopped before testing both ports")
            request("/api/session/stop", "POST", {})
            request("/api/exit", "POST", {})
            if app.wait(timeout=10) != 0:
                raise RuntimeError("Application did not exit cleanly")
        finally:
            if app.poll() is None:
                app.kill()
            app.wait()


def peer(ports, address, allow_timeout=False):
    ui, rtmp, control = ports
    with socket.create_connection((address, control), timeout=3) as conn:
        if conn.makefile("rb").readline() != b"reachable\n":
            raise RuntimeError("Invalid connectivity control")
    print("Peer received the known nonce-free control response on the tested interface.", flush=True)
    for name, port in [("console", ui), ("RTMP", rtmp)]:
        try:
            with socket.create_connection((address, port), timeout=3):
                raise RuntimeError(f"Remote peer reached {name}")
        except OSError as exc:
            if allow_timeout and isinstance(exc, TimeoutError):
                print(f"Peer to {name}: connection timed out")
                continue
            if exc.errno != errno.ECONNREFUSED:
                raise
            print(f"Peer to {name}: connection refused")


def windows_guest(binary, address, ssh_port, identity, known_hosts):
    if sys.platform!="win32" or not all((address, ssh_port, identity, known_hosts)):
        raise SystemExit("Supply a Windows IPv4 interface, loopback VM SSH port, key file and known-hosts file")
    ip = ipaddress.IPv4Address(address)
    if ip.is_loopback or ip.is_unspecified or ip.is_multicast:
        raise SystemExit("Choose the Windows interface's actual unicast address")
    proc=subprocess.Popen([sys.executable,__file__,"--host",str(binary),"--interface",str(ip)],
                          stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True)
    try:
        ports=json.loads(line_with_deadline(proc.stdout,lambda row: row.startswith("[")))
        if len(set(ports))!=3: raise RuntimeError("Test ports must be distinct")
        # Fixed guest command and validated numeric arguments. No application
        # data, session ticket, RTMP key, or SSH key material goes to the peer.
        for name,port in zip(("console","RTMP"),ports[:2]):
            try:
                with socket.create_connection((str(ip),port), timeout=2):
                    raise RuntimeError(f"Windows non-loopback interface reached {name}")
            except (ConnectionRefusedError,TimeoutError) as err:
                print(f"Windows to its own non-loopback {name}: {type(err).__name__}")
        script="import socket, errno, sys\n"+inspect.getsource(peer)+"\npeer(list(map(int,sys.argv[2:])),sys.argv[1],allow_timeout=True)\n"
        subprocess.run(["ssh.exe","-q","-o","BatchMode=yes","-o","IdentitiesOnly=yes",
            "-o","StrictHostKeyChecking=yes","-o","UserKnownHostsFile="+str(known_hosts),
            "-i",str(identity),"-p",str(ssh_port),"ubuntu@127.0.0.1",
            "python3","-",str(ip),*map(str,ports)],input=script,text=True,check=True,timeout=12)
        proc.communicate("finish\n",timeout=15)
        if proc.returncode!=0:
            raise RuntimeError("Windows application acceptance failed")
        print("Windows loopback HTTP and RTMP verified. Test listeners and isolated instance have exited.")
    finally:
        if proc.poll() is None:
            try:
                proc.communicate(timeout=15)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()


def coordinate(binary):
    if sys.platform != "linux" or os.geteuid() != 0:
        raise SystemExit("Run via sudo on a disposable Linux runner with iproute2 and util-linux")
    uid, gid = os.getenv("SUDO_UID", ""), os.getenv("SUDO_GID", "")
    if not uid.isdigit() or int(uid) <= 0 or not gid.isdigit():
        raise SystemExit("Invoke sudo from an unprivileged runner account")
    token = secrets.token_hex(5)
    app, client = "ms-app-" + token, "ms-peer-" + token
    owned = []
    script = str(Path(__file__).resolve())

    def ip(*args):
        subprocess.run(["ip", *args], check=True, timeout=8)

    def unprivileged(name, *args):
        return ["ip", "netns", "exec", name, "setpriv", "--reuid", uid, "--regid", gid,
                "--clear-groups", sys.executable, script, *args]

    proc = None
    try:
        for name in (app, client):
            ip("netns", "add", name)
            owned.append(name)
            ip("-n", name, "link", "set", "lo", "up")
        ip("-n", app, "link", "add", "v-app", "type", "veth", "peer", "name", "v-client", "netns", client)
        for name, iface, addr in [(app, "v-app", APP_IP), (client, "v-client", PEER_IP)]:
            ip("-n", name, "addr", "add", addr+"/30", "dev", iface)
            ip("-n", name, "link", "set", iface, "up")
        proc = subprocess.Popen(unprivileged(app, "--host", str(binary)),
                                stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        ports = json.loads(line_with_deadline(proc.stdout, lambda row: row.startswith("[")))
        if len(set(ports))!=3: raise RuntimeError("Test ports must be distinct")
        subprocess.run(unprivileged(client, "--peer", *map(str, ports)), check=True, timeout=10)
        proc.communicate("finish\n", timeout=15)
        if proc.returncode != 0:
            raise RuntimeError("Loopback host acceptance failed")
    finally:
        if proc and proc.poll() is None:
            # EOF lets the controller reap its child before tearing down veths.
            try:
                proc.communicate(timeout=15)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        for name in reversed(owned):
            ip("netns", "delete", name)


if __name__ == "__main__":
    args = argparse.ArgumentParser(description=__doc__)
    entry = args.add_mutually_exclusive_group(required=True)
    entry.add_argument("--binary", type=Path, help="path to the Linux multistream executable")
    entry.add_argument("--windows-vm", type=Path, help="Windows executable, tested from an existing Ubuntu VM over loopback SSH")
    args.add_argument("--interface", help="Windows non-loopback IPv4 on the tested route")
    args.add_argument("--ssh-port",type=int)
    args.add_argument("--ssh-key",type=Path)
    args.add_argument("--known-hosts",type=Path)
    entry.add_argument("--host", type=Path, help=argparse.SUPPRESS)
    entry.add_argument("--peer", type=int, nargs=3, help=argparse.SUPPRESS)
    run = args.parse_args()
    if run.host:
        host(run.host,run.interface or APP_IP)
    elif run.peer:
        peer(run.peer,APP_IP)
    elif run.windows_vm:
        windows_guest(run.windows_vm.resolve(),run.interface,run.ssh_port,run.ssh_key,run.known_hosts)
    else:
        coordinate(run.binary.resolve())
