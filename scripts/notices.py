"""Rebuild license notices and a CycloneDX inventory for the actual release targets."""
import argparse
from collections import defaultdict
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
ASSETS = ROOT / "internal/localui"
RELEASE_GO = json.loads((ROOT / "scripts/release-versions.json").read_text(encoding="utf-8"))["go"]
ENV = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0",
           GOTOOLCHAIN=RELEASE_GO, GOWORK="off", GOEXPERIMENT="")
TARGETS = [(system, arch) for system in ("windows", "linux", "darwin") for arch in ("amd64", "arm64")]
PROTO = "stream_list.proto"
APP = "multistream"
EXCEPTION = "github.com/sunfish-shogi/bufseekio"
GAX = "github.com/googleapis/gax-go/v2"
KEYRING = "github.com/zalando/go-keyring"


def go(*args, target=None, cwd=ROOT):
    env = ENV if target is None else dict(ENV, GOOS=target[0], GOARCH=target[1])
    return subprocess.check_output(["go", *args], cwd=cwd, env=env, encoding="utf-8")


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


def detect_licenses(text):
    """Match the forms we have reviewed. The version and module sum are checked separately."""
    text = " ".join(text.lower().split())
    ids = set()
    if "gnu general public license version 3, 29 june 2007" in text:
        ids.add("GPL-3.0-only")
    if "apache license version 2.0" in text or "licensed under the apache license, version 2.0" in text:
        ids.add("Apache-2.0")
    if "permission is hereby granted, free of charge" in text:
        ids.add("MIT")
    if "permission to use, copy, modify, and" in text:
        ids.add("ISC")
    if "redistribution and use in source and binary forms" in text:
        ids.add("BSD-3-Clause" if "neither the name" in text else "BSD-2-Clause")
    return ids


def root_licenses(root):
    licenses = [f for f in notices(root) if f.name.lower().startswith(("license", "licence"))]
    return set().union(*(detect_licenses(read(f)) for f in licenses))


def verify_module(record, module, usage, root=None):
    name = module["Path"]
    if module.get("Replace") or module.get("Version") != record["version"] or record["usage"] != usage:
        raise ValueError("Review changed dependency or scope: " + name)
    if not record["sum"].startswith("h1:") or (module.get("Sum") and record["sum"] != module["Sum"]):
        raise ValueError("Review module checksum: " + name)
    if root is not None:
        if not module.get("Sum"):
            raise ValueError("Missing verified module checksum: " + name)
        observed = root_licenses(root)
        if name in (GAX, KEYRING):
            observed.add("Apache-2.0")  # reviewed source headers collected separately
        if name == EXCEPTION and usage == "graph-only" and not observed:
            observed.add("NOASSERTION")
        if not observed or observed != set(record["licenses"]) or (usage != "graph-only" and "NOASSERTION" in observed):
            raise ValueError("Review license texts: " + name)


def verify_graph(review, modules, linked, full):
    if set(review) != set(modules):
        raise ValueError("Review dependency graph changes: " + ", ".join(sorted(set(review) ^ set(modules))))
    for name, module in modules.items():
        usage = ("indirect" if module.get("Indirect") else "direct") if name in linked else "graph-only"
        verify_module(review[name], module, usage, Path(module["Dir"]) if name in linked else None)
    if full:
        # A download of the full graph can expand go.sum. Keep that operation
        # separate from the application checkout and verify against the review.
        with tempfile.TemporaryDirectory() as directory:
            for filename in ("go.mod", "go.sum"):
                shutil.copyfile(ROOT / filename, Path(directory) / filename)
            archives = {m["Path"]: m for m in objects(go("mod", "download", "-json", "all", cwd=directory))}
            if set(archives) != set(review):
                raise ValueError("Unexpected set of downloaded modules")
            for name, module in archives.items():
                verify_module(review[name], module, review[name]["usage"], Path(module["Dir"]))


def graph():
    usage = defaultdict(set)
    edges = defaultdict(set)
    files = defaultdict(set)
    directories = defaultdict(set)
    for target in TARGETS:
        fields = "Dir,Module,ImportPath,Imports,GoFiles,CgoFiles,SFiles,CFiles,EmbedFiles"
        packages = list(objects(go("list", "-mod=readonly", "-deps", "-json=" + fields,
                                   "./cmd/multistream", target=target)))
        by_path = {}
        for package in packages:
            module = package.get("Module", {})
            name = APP if module.get("Main") else module.get("Path", "go")
            if name == APP and package["ImportPath"].endswith("/proto/youtube"):
                name = PROTO
            by_path[package["ImportPath"]] = name
            usage[name].add("/".join(target))
            if name not in (APP, PROTO):
                directory = Path(package["Dir"])
                directories[name].add(directory)
                for group in ("GoFiles", "CgoFiles", "SFiles", "CFiles", "EmbedFiles"):
                    files[name].update(directory / f for f in package.get(group, []))
        for package in packages:
            source = by_path[package["ImportPath"]]
            for path in package.get("Imports", []):
                dest = by_path.get(path)
                if dest and dest != source:
                    edges[source].add(dest)
    return usage, edges, directories, files


def comments(text, start, end=None):
    """Extract just a license comment, never application code."""
    start_at = text.index(start)
    a = text.rfind("\n", 0, start_at) + 1
    b = text.index(end, start_at) + len(end) if end else text.index("\n\n", start_at)
    lines = text[a:b].strip().splitlines()
    if not lines or any(not line.lstrip().startswith("//") for line in lines):
        raise ValueError("Expected a license comment for " + start)
    return "\n".join(line.lstrip()[2:].strip() for line in lines).strip()


def file_licenses(name, root, selected):
    """Preserve additional notices shipped inside actual source files, across architectures."""
    result = {}
    if name == GAX:
        for filename in ("apierror/internal/proto/custom_error.pb.go", "apierror/internal/proto/error.pb.go",
                         "internal/version.go"):
            result[filename] = comments(read(root / filename), "Copyright")
    elif name == KEYRING:
        result["keyring_darwin.go"] = comments(read(root / "keyring_darwin.go"), "Copyright")
    elif name == "github.com/molecule-man/go-brrr":
        # The Arm port is offered under MIT OR Apache-2.0 WITH LLVM-exception. Use MIT.
        result["internal/encoder/log2.go"] = comments(read(root / "internal/encoder/log2.go"), "Ported from")
    elif name == "go":
        for filename, start, end in (
            ("src/runtime/memmove_amd64.s", "Derived from Inferno", "// THE SOFTWARE."),
            ("src/math/exp_amd64.s", "The method is based", 'without any obligation."'),
            ("src/crypto/internal/fips140/aes/aes_generic.go", "This Go implementation is derived",
             "THE POSSIBILITY OF SUCH DAMAGE."),
            ("src/crypto/internal/fips140/edwards25519/scalar.go", "fiat-crypto code comes",
             "THE POSSIBILITY OF SUCH DAMAGE."),
        ):
            result[filename] = comments(read(root / filename), start, end)
        for path in sorted(selected):
            if path.parent == root / "src/math" and path.suffix == ".go":
                text = read(path)
                if "Permission to use, copy" in text:
                    result[path.relative_to(root).as_posix()] = comments(text, "Copyright (C)", "is preserved.")
    if name in (GAX, KEYRING) and any("Apache-2.0" not in detect_licenses(t) for t in result.values()):
        raise ValueError("Review changed Apache headers in " + name)
    if not all(root / f in selected for f in result):
        raise ValueError("Review file-specific notices in " + name)
    return result


def spdx(ids):
    return [{"license": {"id": identifier}} for identifier in sorted(ids)]


def collect(root, selected, paths, name):
    sources = {}
    visited = set()
    for path in paths:
        while path.is_relative_to(root) and path not in visited:
            visited.add(path)
            for notice in notices(path):
                sources[notice.relative_to(root).as_posix()] = read(notice)
            if path == root:
                break
            path = path.parent
    if not sources:
        raise ValueError("Missing license for " + name)
    sources.update(file_licenses(name, root, selected))
    # Preserve per-file copyright statements (including different authors or
    # years than the module LICENSE). Avoid duplicating a full license per file.
    holders = set()
    for path in selected:
        if path.suffix not in {".go", ".s", ".h", ".c"}:
            continue
        with path.open("rb") as stream:
            text = stream.read(8192).decode("utf-8", errors="replace")
        for line in text.splitlines():
            line = line.lstrip(" \t*/")
            if re.match(r"(?i)^copyright\s+(?:\(c\)\s*|©\s*)?\d{4}\b", line):
                holders.add(" ".join(line.split()))
    if holders:
        sources["source file copyright notices"] = "\n".join(sorted(holders))
    return sources


def build(full=False):
    usage, edges, directories, files = graph()
    review = json.loads(read(ROOT / "scripts/license-review.json"))
    modules = {m["Path"]: m for m in objects(go("list", "-mod=readonly", "-m", "-json", "all"))
               if not m.get("Main")}
    linked = set(directories) - {"go"}
    verify_graph(review, modules, linked, full)
    go_root = Path(go("env", "GOROOT").strip())
    go_version = go("env", "GOVERSION").strip()
    if go_version != RELEASE_GO:
        raise ValueError("Unexpected release compiler")
    components = {}
    sources = {}
    for name in sorted(directories):
        if name == "go":
            root, version, scope = go_root, go_version, "runtime"
            licenses = spdx(root_licenses(root) | {"MIT", "SunPro", "BSD-1-Clause"})
            licenses.append({"license": {"name": "Public domain notices for Rijndael and amd64 exp"}})
        else:
            root, version = Path(modules[name]["Dir"]), modules[name]["Version"]
            scope = review[name]["usage"]
            licenses = spdx(review[name]["licenses"])
        properties = [{"name": "multistream:scope", "value": scope},
                      {"name": "multistream:targets", "value": ",".join(sorted(usage[name]))}]
        if name != "go":
            properties.append({"name": "go:module:h1", "value": review[name]["sum"]})
        components[name] = {"type": "library", "name": name, "version": version,
                            "bom-ref": name + "@" + version, "licenses": licenses, "properties": properties}
        for filename, contents in collect(root, files[name], directories[name], name).items():
            sources[name, version, filename] = contents
    intro = ["OBS MultiDanmakuPlugin", read(ROOT / "LICENSE"),
             "YouTube stream_list.proto and generated bindings. Google Developers code sample, "
             "Apache License 2.0. https://developers.google.com/youtube/data/live/streaming-live-chat\n"
             "Local changes: Go package option and the google.protobuf.Duration import.\n\n"
             "Arm log2 code in github.com/molecule-man/go-brrr uses its MIT option."]
    sections = {}
    for (name, version, filename), body in sorted(sources.items()):
        digest = hashlib.sha256(body.encode()).digest()
        names, _ = sections.setdefault(digest, ([], body))
        names.append(f"{name} {version} / {filename}")
    for names, body in sections.values():
        intro.append("\n".join(names) + "\n\n" + body)
    components[PROTO] = {
        "type": "file", "name": "YouTube Live stream_list.proto", "bom-ref": PROTO,
        "hashes": [{"alg": "SHA-256", "content": hashlib.sha256(
            (ROOT / "proto/youtube/stream_list.proto").read_bytes().replace(b"\r\n", b"\n")).hexdigest()}],
        "licenses": spdx({"Apache-2.0"})}
    refs = {key: v["bom-ref"] for key, v in components.items()}
    refs[APP] = APP
    if set(refs) != set(usage):
        raise ValueError("Component coverage does not match linked packages")
    inventory = {
        "bomFormat": "CycloneDX", "specVersion": "1.5", "version": 1,
        "metadata": {"component": {"type": "application", "name": "OBS MultiDanmakuPlugin",
                                   "bom-ref": APP, "licenses": spdx({"GPL-3.0-only"})}},
        "components": [components[k] for k in sorted(components)],
        "dependencies": [{"ref": refs[name], "dependsOn": sorted(refs[d] for d in edges[name])}
                         for name in sorted(refs)]}
    write(ASSETS / "notices.txt", "\n\n".join(intro))
    write(ASSETS / "sbom.json", json.dumps(inventory, indent=2))
    print(f"{len(TARGETS)} targets, {len(linked)} Go modules, {len(components)} components, "
          f"{len(review)} module versions checked, full archive review={full}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--all-modules", action="store_true", help="verify even archives not linked into the program")
    build(parser.parse_args().all_modules)
