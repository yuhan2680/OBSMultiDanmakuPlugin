"""Regenerate the embedded license inventory for all six release targets."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

ROOT = Path(__file__).resolve().parents[1]
ASSETS = ROOT / "internal/localui"
RELEASE_GO = json.loads((ROOT / "scripts/release-versions.json").read_text(encoding="utf-8"))["go"]
ENV = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0", GOTOOLCHAIN=RELEASE_GO)


def go(*args, target=None):
    env = ENV if target is None else dict(ENV, GOOS=target[0], GOARCH=target[1])
    return subprocess.check_output(["go", *args], cwd=ROOT, env=env, encoding="utf-8")


def objects(data):
    decoder = json.JSONDecoder()
    data = data.lstrip()
    while data:
        record, end = decoder.raw_decode(data)
        yield record
        data = data[end:].lstrip()


def notices(folder):
    return [p for p in folder.iterdir() if p.is_file() and
            re.fullmatch(r"(licen[cs]e|notice|patents|copying|copyright|third.party)([._-].*)?",
                         p.name, re.I) and p.suffix.lower() not in (".go", ".py")]


def read(path):
    return path.read_text(encoding="utf-8-sig").strip()


def write(path, content):
    path.write_bytes((content + "\n").encode("utf-8"))


def license_ids(root):
    # The pinned OpenTelemetry LICENSE includes a BSD notice for portions.
    paths = sorted(p for p in notices(root) if p.name.lower().startswith(("license", "licence")))
    text = " ".join(" ".join(read(path) for path in paths).lower().split())
    ids = []
    if "gnu general public license version 3, 29 june 2007" in text:
        ids.append("GPL-3.0-only")
    if "apache license version 2.0" in text:
        ids.append("Apache-2.0")
    if "permission is hereby granted, free of charge" in text:
        ids.append("MIT")
    if "permission to use, copy, modify, and" in text:
        ids.append("ISC")
    if "redistribution and use in source and binary forms" in text:
        ids.append("BSD-3-Clause" if "neither the name" in text else "BSD-2-Clause")
    if not ids:
        raise ValueError("Review license text in " + str(root))
    return [{"license": {"id": identifier}} for identifier in ids]


def main():
    packages = {}
    for target_os in ("windows", "linux", "darwin"):
        for arch in ("amd64", "arm64"):
            for pkg in objects(go("list", "-deps", "-json", "./cmd/multistream", target=(target_os, arch))):
                packages[pkg["Dir"]] = pkg
    modules = {m["Path"]: m for m in objects(go("list", "-m", "-json", "all"))}
    go_root = Path(go("env", "GOROOT").strip())
    go_version = go("env", "GOVERSION").strip()
    sources = {}
    components = {}
    for pkg in packages.values():
        mod = pkg.get("Module")
        if mod and mod.get("Main"):
            continue
        if mod:
            name, version, root = mod["Path"], mod["Version"], Path(mod["Dir"])
        else:
            name, version, root = "go", go_version, go_root
        if name not in components:
            components[name] = {"type": "library", "name": name,
                                "version": version, "bom-ref": name + "@" + version,
                                "licenses": license_ids(root)}
        comp = components[name]
        if mod and modules[name].get("Sum"):
            comp["properties"] = [{"name": "go:module:h1", "value": modules[name]["Sum"]}]
        directory = Path(pkg["Dir"])
        while directory.is_relative_to(root):
            for p in notices(directory):
                sources[(name, version, p.relative_to(root).as_posix())] = p
            if directory == root:
                break
            directory = directory.parent
    # Nested genproto modules carry their own copies at module root. Fail the
    # build if a future direct or transitive dependency has no discoverable text.
    missing = set(components) - {name for name, _, _ in sources}
    if missing:
        raise ValueError("Review missing licenses for " + ", ".join(sorted(missing)))
    intro = ["OBS MultiDanmakuPlugin", read(ROOT / "LICENSE"),
             "YouTube stream_list.proto and generated bindings. Google Developers code sample, "
             "Apache License 2.0. https://developers.google.com/youtube/data/live/streaming-live-chat"]
    sections = {}
    for (name, version, filename), path in sorted(sources.items()):
        body = read(path)
        digest = hashlib.sha256(body.encode()).digest()
        names, _ = sections.setdefault(digest, ([], body))
        names.append(f"{name} {version} / {filename}")
    for names, body in sections.values():
        intro.append("\n".join(names) + "\n\n" + body)
    write(ASSETS / "notices.txt", "\n\n".join(intro))
    components["stream_list.proto"] = {
        "type": "file", "name": "YouTube Live stream_list.proto",
        "hashes": [{"alg": "SHA-256", "content": hashlib.sha256(
            (ROOT / "proto/youtube/stream_list.proto").read_bytes().replace(b"\r\n", b"\n")).hexdigest()}],
        "licenses": [{"license": {"id": "Apache-2.0"}}]}
    write(ASSETS / "sbom.json", json.dumps({
        "bomFormat": "CycloneDX", "specVersion": "1.5", "version": 1,
        "components": [components[k] for k in sorted(components)]}, indent=2))


if __name__ == "__main__":
    main()
