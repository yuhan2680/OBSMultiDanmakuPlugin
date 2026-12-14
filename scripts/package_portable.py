"""Build both Windows portable bundles using only the matching Git tree and release artifacts."""
from __future__ import annotations

import hashlib
import io
import json
import os
from pathlib import Path, PurePosixPath
import posixpath
import re
import struct
import subprocess
import tempfile
from urllib.parse import quote, unquote
import zipfile

ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "dist"
REPOSITORY = "https://github.com/yuhan2680/OBSMultiDanmakuPlugin"
TARGETS = {"amd64": ("x64", 0x8664), "arm64": ("ARM64", 0xAA64)}
STATIC = {
    "README.md", "LICENSE", "TODO.md", "internal/localui/notices.txt",
    "internal/localui/sbom.json", "internal/localui/privacy.md",
    "docs/media/sync.mp4",
    "scripts/clean-windows/prepare.ps1", "scripts/clean-windows/verify.ps1",
    "scripts/clean-windows/compare.ps1", "scripts/clean-windows/run.ps1",
}
COMMANDS = {
    "测试纯净系统": "CleanInstall",
    "准备沙盒": "Sandbox",
    "比对两份报告": "Compare",
}


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def require(ok: bool, reason: str) -> None:
    if not ok:
        raise ValueError(reason)


def windows_text(text: str) -> bytes:
    return text.replace("\r\n", "\n").replace("\n", "\r\n").encode("utf-8-sig")


def git(*args: str) -> bytes:
    return subprocess.check_output(["git", *args], cwd=ROOT)


def source_archive(commit: str) -> bytes:
    # Keep the commit's UTC timestamp. A developer's Git settings must not
    # turn the source into CRLF on a Windows packaging machine.
    return subprocess.check_output(
        ["git", "-c", "core.autocrlf=false", "-c", "core.eol=lf",
         "archive", "--format=zip", commit],
        cwd=ROOT, env={**os.environ, "TZ": "UTC0"})


def guide_links(name: str, data: bytes, packaged: set[str], tracked: set[str], commit: str) -> bytes:
    """Keep local resources offline and pin source-only links to this exact build."""
    def resolve(match: re.Match) -> str:
        path = unquote(match[1])
        target = posixpath.normpath(posixpath.join(posixpath.dirname(name), path))
        if target in packaged:
            return match[0]
        require(target in tracked, f"broken local link in {name}: {path}")
        return f"]({REPOSITORY}/blob/{commit}/{quote(target)}"

    # The developer guides refer to sibling source directories using ../.
    # Match just the path, leaving any query, anchor and closing ')' intact.
    text = re.sub(r"\]\(((?:\.\./)+[^()?#\s]+)(?=[?#)])", resolve, data.decode("utf-8"))
    return text.encode("utf-8")


def common_files(source: bytes, commit: str) -> dict[str, bytes]:
    # Never include working files such as private settings or browser profiles.
    result = {"source.zip": source}
    with zipfile.ZipFile(io.BytesIO(source)) as repo:
        require(repo.comment == commit.encode("ascii"), "wrong Git archive revision")
        for name in repo.namelist():
            path = PurePosixPath(name)
            if name.endswith("/"):
                continue
            docs = path.parts[0] == "docs" and path.suffix in {".md", ".png", ".zip"}
            extra = path.parts[0] == "extras" and path.suffix in {".js", ".mjs", ".md", ".css", ".html", ".json"}
            if name in STATIC or docs or (extra and not name.endswith(".test.mjs")):
                data = repo.read(name)
                if name.endswith(".ps1"):
                    data = windows_text(data.decode("utf-8-sig"))
                result[name] = data
        tracked, packaged = set(repo.namelist()), set(result)
        for name in packaged:
            if name.startswith("docs/") and name.endswith(".md"):
                result[name] = guide_links(name, result[name], packaged, tracked, commit)
    require(STATIC.issubset(result), "missing documentation or Windows checks")
    require("extras/browser-chat/manifest.json" in result, "browser extension missing")
    for title, mode in COMMANDS.items():
        cmd = (
            '@echo off\r\nsetlocal DisableDelayedExpansion\r\n'
            '"%SystemRoot%\\System32\\WindowsPowerShell\\v1.0\\powershell.exe" -NoProfile '
            f'-ExecutionPolicy RemoteSigned -File "%~dp0run.ps1" -Mode {mode}\r\n'
            'set "rc=%ERRORLEVEL%"\r\npause\r\nexit /b %rc%\r\n'
        )
        result[f"scripts/clean-windows/{title}.cmd"] = cmd.encode("ascii")
    return result


def verify_program(data: bytes, metadata: bytes, name: str, arch: str, commit: str, compiler: str,
                   system: str = "windows") -> None:
    manifest = json.loads(metadata)
    require(manifest.get("schema") == "multistream.release/v1", "invalid release metadata")
    require(manifest.get("service") == "multistream" and manifest.get("dirty") is False, "not a clean build")
    require(manifest.get("commit") == commit, "program and source revisions differ")
    require(manifest.get("target") == {"os": system, "arch": arch}, "wrong target")
    require(manifest["builder"]["go_version"] == compiler, "wrong Go compiler")
    artifact = manifest["artifact"]
    require(artifact["name"] == name and artifact["bytes"] == len(data) and
            artifact["sha256"] == digest(data), "program digest mismatch")
    if system == "linux":
        machine = {"amd64": 62, "arm64": 183}[arch]
        require(data[:6] == b"\x7fELF\x02\x01" and data[18:20] == struct.pack("<H", machine), "wrong ELF machine")
        return
    if system == "darwin":
        machine = {"amd64": 0x01000007, "arm64": 0x0100000c}[arch]
        require(data[:8] == struct.pack("<II", 0xfeedfacf, machine), "wrong Mach-O machine")
        return
    require(system == "windows", "unsupported OS")
    require(len(data) >= 64 and data[:2] == b"MZ", "not a Windows program")
    start = struct.unpack_from("<I", data, 0x3c)[0]
    require(data[start:start + 6] == b"PE\0\0" + struct.pack("<H", TARGETS[arch][1]), "wrong PE machine")


def checked_contents(files: dict[str, bytes]) -> dict[str, bytes]:
    require(len(set(n.casefold() for n in files)) == len(files), "duplicate Windows file names")
    checks = "".join(f"{digest(files[k])}  {k}\n" for k in sorted(files)).encode("utf-8")
    return {**files, "SHA256SUMS": checks}


def verify_bundle(src: Path, files: dict[str, bytes]) -> None:
    with zipfile.ZipFile(src) as archive:
        expected = checked_contents(files)
        require(sorted(archive.namelist()) == sorted(expected), "unexpected bundle entries")
        for entry in archive.infolist():
            data = expected[entry.filename]
            require(entry.file_size == len(data) and entry.external_attr == 0o100644 << 16 and
                    archive.read(entry) == data, f"bundle verification failed for {entry.filename}")


def write_bundle(files: dict[str, bytes], dest: Path) -> None:
    with tempfile.TemporaryDirectory(dir=dest.parent) as temp:
        work = Path(temp) / dest.name
        with zipfile.ZipFile(work, "w") as archive:
            for name, data in sorted(checked_contents(files).items()):
                path = PurePosixPath(name)
                require(not path.is_absolute() and ".." not in path.parts and not set(name) & set("\\:\r\n"),
                        "unsafe file name")
                # Use the ZIP epoch and a fixed mode so a retry has the same checksum.
                entry = zipfile.ZipInfo(name)
                entry.create_system = 3
                entry.external_attr = 0o100644 << 16
                archive.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=7)
        verify_bundle(work, files)
        work.replace(dest)
    checksum = digest(dest.read_bytes())
    Path(str(dest) + ".sha256").write_bytes(f"{checksum}  {dest.name}\n".encode("ascii"))
    print(f"{checksum}  {dest.name}")


def bundle_contents(files: dict[str, bytes], program: bytes, metadata: bytes, arch: str, commit: str) -> dict[str, bytes]:
    label = TARGETS[arch][0]
    name = f"multistream-windows-{arch}.exe"
    meta = name + ".release.json"
    help_text = f"""OBS 多平台直播台 · Windows {label}
版本 {commit}

1. 先解压全部文件，双击 {name}。
2. 在打开的控制台粘贴直播间网址，点击「连接聊天」。只看评论不用开 OBS。
3. 需要推流时，先确认平台授权、频道和直播可见范围，再按 docs\\obs.md 配置。
4. 关闭网页后程序会继续运行。结束时请在控制台或系统托盘选择「退出」。

使用说明见 README.md，更多平台的接入方法见 docs\\rooms.md。
如需独立联调，双击「实播联调.cmd」。试播前核对平台可见范围和 OBS 场景。详见 docs\\live-acceptance.md。
如需检查同步，录下测试片在播放器中的画面和声音，双击「音画检查.cmd」选择本机 MP4。
双击「播放器比对.cmd」，分别选择本机、YouTube、哔哩哔哩和 Twitch 的录屏，生成离线比对报告。
已有实播联调和播放器比对的两份 JSON 时，可双击「联调复核.cmd」对照同一场试播的结果。
可选浏览器扩展在 extras\\browser-chat。普通使用无需执行 scripts 内的测试脚本。
本地测试只需在程序里填写凭据。请勿在 Issues 中发送 Cookie、密钥或带有登录信息的截图。

许可证见 LICENSE。source.zip 是对应提交的源码，含依赖版本和构建说明。
技术文档中的源码链接会打开 GitHub。离线时可解压 source.zip 查看同一版本。
第三方清单、许可证和隐私说明见 internal\\localui。文件校验值见 SHA256SUMS。
{REPOSITORY}/tree/{commit}
"""
    launch = (
        '@echo off\r\nsetlocal DisableDelayedExpansion\r\n'
        'pushd "%~dp0" || exit /b 1\r\n'
        f'"%~dp0{name}" -live-check\r\n'
        'set "rc=%ERRORLEVEL%"\r\npopd\r\npause\r\nexit /b %rc%\r\n'
    )
    bundle = {**files, name: program, meta: metadata, "使用说明.txt": windows_text(help_text),
              "实播联调.cmd": launch.encode("ascii"),
              "音画检查.cmd": launch.replace(" -live-check", " -sync-check").encode("ascii"),
              "播放器比对.cmd": launch.replace(" -live-check", " -sync-check -players").encode("ascii"),
              "联调复核.cmd": launch.replace(" -live-check", " -review").encode("ascii")}
    return bundle


def main() -> None:
    commit = git("rev-parse", "HEAD").decode("ascii").strip()
    source = source_archive(commit)
    files = common_files(source, commit)
    with zipfile.ZipFile(io.BytesIO(source)) as repo:
        compiler = json.loads(repo.read("scripts/release-versions.json"))["go"]
    for arch, (label, _) in TARGETS.items():
        name = f"multistream-windows-{arch}.exe"
        meta = name + ".release.json"
        program = (DIST / name).read_bytes()
        metadata = (DIST / meta).read_bytes()
        verify_program(program, metadata, name, arch, commit, compiler)
        bundle = bundle_contents(files, program, metadata, arch, commit)
        write_bundle(bundle, DIST / f"MultiDanmaku-{commit[:7]}-windows-{label.lower()}.zip")


if __name__ == "__main__":
    main()
