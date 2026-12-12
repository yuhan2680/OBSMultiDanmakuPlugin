"""Check the complete release against Git and build an upload directory from explicit names."""
from __future__ import annotations

import argparse
import io
import json
from pathlib import Path
import re
import subprocess
import zipfile

from package_portable import (DIST, TARGETS, bundle_contents, common_files, digest, git, require,
                              source_archive, verify_bundle, verify_program)

AUDIT = ("LICENSE", "go.mod", "go.sum", "scripts/release-versions.json", "scripts/license-review.json",
         "internal/localui/notices.txt", "internal/localui/sbom.json", "internal/localui/privacy.md")
INDEX = "RELEASE.json"


def read_file(path: Path) -> bytes:
    require(path.is_file() and not path.is_symlink(), f"not a regular file: {path.name}")
    return path.read_bytes()


def receipt(data: bytes) -> dict:
    return {"sha256": digest(data), "bytes": len(data)}


def check_binary(path: Path, system: str, arch: str, commit: str, compiler: str, metadata: dict) -> None:
    # The adjacent JSON alone cannot establish which commit a program contains.
    info = json.loads(subprocess.check_output(["go", "version", "-m", "-json", str(path)]))
    settings = {s["Key"]: s.get("Value", "") for s in info["Settings"]}
    expected = {"GOOS": system, "GOARCH": arch, "CGO_ENABLED": "0", "-trimpath": "true",
                "vcs": "git", "vcs.revision": commit, "vcs.modified": "false", "vcs.time": metadata["source_date"]}
    require(info["Path"] == "github.com/yuhan2680/OBSMultiDanmakuPlugin/cmd/multistream" and
            info["GoVersion"] == compiler and info["Main"]["Version"] == metadata["version"] and
            expected.items() <= settings.items(), f"unexpected Go build information for {path.name}")


def inventory(folder: Path, commit: str) -> dict:
    require(re.fullmatch(r"[0-9a-f]{40}", commit), "expected the full Git SHA")
    source = source_archive(commit)
    files = common_files(source, commit)
    with zipfile.ZipFile(io.BytesIO(source)) as repo:
        compiler = json.loads(repo.read("scripts/release-versions.json"))["go"]
        audit = {name: receipt(repo.read(name)) for name in AUDIT}
    checks = ""
    assets = {}
    for system in ("darwin", "linux", "windows"):
        for arch, (label, _) in TARGETS.items():
            name = f"multistream-{system}-{arch}" + (".exe" if system == "windows" else "")
            meta = name + ".release.json"
            program = read_file(folder / name)
            metadata = read_file(folder / meta)
            verify_program(program, metadata, name, arch, commit, compiler, system)
            check_binary(folder / name, system, arch, commit, compiler, json.loads(metadata))
            assets[name] = receipt(program)
            assets[meta] = receipt(metadata)
            checks += f"{assets[name]['sha256']}  {name}\n"
            if system == "windows":
                bundle = f"MultiDanmaku-{commit[:7]}-windows-{label.lower()}.zip"
                assets[bundle] = receipt(read_file(folder / bundle))
                verify_bundle(folder / bundle, bundle_contents(files, program, metadata, arch, commit))
                checksum = read_file(folder / (bundle + ".sha256"))
                require(checksum == f"{assets[bundle]['sha256']}  {bundle}\n".encode("ascii"),
                        f"invalid checksum file for {bundle}")
                assets[bundle + ".sha256"] = receipt(checksum)
    sums = read_file(folder / "SHA256SUMS")
    require(sums == checks.encode("ascii"), "incorrect or incomplete SHA256SUMS")
    assets["SHA256SUMS"] = receipt(sums)
    return {"schema": "multistream.distribution/v1", "commit": commit, "compiler": compiler,
            "source": receipt(source), "review": audit, "assets": assets}


def encode(index: dict) -> bytes:
    return (json.dumps(index, indent=2, sort_keys=True) + "\n").encode("ascii")


def stage(src: Path, dest: Path, index: dict) -> None:
    dest.mkdir(parents=False, exist_ok=False)
    for name, expected in index["assets"].items():
        data = read_file(src / name)
        require(receipt(data) == expected, f"changed during packaging: {name}")
        (dest / name).write_bytes(data)
    (dest / INDEX).write_bytes(encode(index))


def verify_stage(folder: Path, index: dict) -> dict:
    data = read_file(folder / INDEX)
    require(data == encode(index), "distribution manifest differs from the checked build")
    assets = {**index["assets"], INDEX: receipt(data)}
    require({p.name for p in folder.iterdir()} == set(assets), "unexpected files in the upload directory")
    return assets


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--commit", help="expected full Git commit (default: HEAD)")
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--stage", type=Path, help="write only verified files into a new directory")
    group.add_argument("--check-stage", type=Path, help="recheck a staged directory without uploading")
    group.add_argument("--publish", type=Path, help="upload a verified directory in the published Release workflow")
    args = parser.parse_args()
    commit = git("rev-parse", "HEAD").decode("ascii").strip()
    require(args.commit is None or args.commit == commit, "checkout does not match the selected commit")
    folder = args.publish or args.check_stage or DIST
    index = inventory(folder, commit)
    if args.stage:
        stage(folder, args.stage, index)
    if args.stage or args.check_stage or args.publish:
        assets = verify_stage(args.stage or folder, index)
    print(f"Verified {len(index['assets'])} files for {commit}, {INDEX} sha256:{digest(encode(index))}", flush=True)
    if args.publish:
        from publish_release import publish
        publish(folder, commit, assets)


if __name__ == "__main__":
    main()
