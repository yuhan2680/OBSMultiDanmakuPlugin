"""Exercise the production vault adapter against a disposable OS credential store."""
import os
from pathlib import Path
import secrets
import shlex
import subprocess
import sys
import tempfile


def check(*args, **options):
    return subprocess.run(args, check=True, timeout=90, **options)


def round_trip(binary):
    check(binary, "-test.run=^TestIsolatedDesktopVault$", "-test.v", "-test.timeout=45s",
          env=dict(os.environ, MULTISTREAM_DISPOSABLE_VAULT="1"))


def linux_session(binary):
    # The parent created the home, private bus and private daemon control dir.
    daemon = ["gnome-keyring-daemon", "--components=secrets",
              "--control-directory", os.environ["GNOME_KEYRING_CONTROL"]]
    check(*daemon, "--unlock", input=secrets.token_hex(20).encode(), stdout=subprocess.DEVNULL)
    check(*daemon, "--start", stdout=subprocess.DEVNULL)
    round_trip(binary)


def linux(folder, binary):
    env = dict(os.environ)
    for name, sub in {"HOME":"home", "XDG_RUNTIME_DIR":"runtime", "XDG_DATA_HOME":"data",
                      "XDG_CONFIG_HOME":"config", "GNOME_KEYRING_CONTROL":"keyring"}.items():
        path = folder / sub
        path.mkdir(mode=0o700)
        env[name] = str(path)
    for name in ("DBUS_SESSION_BUS_ADDRESS", "DISPLAY", "WAYLAND_DISPLAY"):
        env.pop(name, None)
    check("dbus-run-session", "--", sys.executable, str(Path(__file__).resolve()),
          "--private-bus", str(binary), env=env)


def macos(folder, binary):
    # The backend calls /usr/bin/security directly and resolves the default
    # keychain. Only use a disposable runner account for this test.
    def security(*args, capture=False):
        return check("/usr/bin/security", *args,
                     stdout=subprocess.PIPE if capture else subprocess.DEVNULL,
                     text=True).stdout

    previous = shlex.split(security("list-keychains", "-d", "user", capture=True))
    default = shlex.split(security("default-keychain", "-d", "user", capture=True))
    if len(default) != 1:
        raise RuntimeError("Cannot identify the runner's default keychain")
    keychain = str(folder / "test.keychain-db")
    password = secrets.token_hex(20)
    security("create-keychain", "-p", password, keychain)
    try:
        security("list-keychains", "-d", "user", "-s", keychain)
        security("default-keychain", "-d", "user", "-s", keychain)
        security("unlock-keychain", "-p", password, keychain)
        active = shlex.split(security("default-keychain", "-d", "user", capture=True))
        if len(active) != 1 or Path(active[0]).resolve() != Path(keychain):
            raise RuntimeError("Temporary keychain did not become the default")
        round_trip(binary)
    finally:
        try:
            security("default-keychain", "-d", "user", "-s", *default)
        finally:
            try:
                security("list-keychains", "-d", "user", "-s", *previous)
            finally:
                security("delete-keychain", keychain)


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "--private-bus":
        linux_session(sys.argv[2])
    else:
        with tempfile.TemporaryDirectory() as name:
            folder = Path(name).resolve()
            binary = folder / "vault.test"
            check("go", "test", "-c", "-o", binary, "./internal/config")
            if sys.platform == "linux":
                linux(folder, binary)
            elif sys.platform == "darwin":
                macos(folder, binary)
            else:
                raise SystemExit("Run on Linux or macOS")
