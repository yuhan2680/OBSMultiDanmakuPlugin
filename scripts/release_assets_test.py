"""Offline distribution checks. No test contacts or modifies a GitHub release."""
import contextlib
import io
import json
import os
from pathlib import Path
import posixpath
import re
import struct
import tempfile
import unittest
from unittest import mock
from urllib.parse import unquote, urlsplit
import zipfile

import package_portable as portable
from publish_release import missing, publish
import release_assets as release

SHA = "f" * 40
REPO = "sample/project"


def asset(name, data):
    return {"name": name, "size": len(data), "state": "uploaded", "digest": "sha256:" + portable.digest(data)}


class Files(unittest.TestCase):
    def test_documentation_in_portable_archive(self):
        commit = portable.git("rev-parse", "HEAD").decode("ascii").strip()
        source = portable.source_archive(commit)
        files = portable.common_files(source, commit)
        self.assertEqual(files["source.zip"], source)
        prefix = f"{portable.REPOSITORY}/blob/{commit}/"
        with zipfile.ZipFile(io.BytesIO(source)) as tree:
            names = set(tree.namelist())
        for name, data in files.items():
            if not name.endswith(".md"):
                continue
            text = data.decode("utf-8")
            links = re.findall(r"\]\(([^)\s]+)\)", text) + re.findall(r'<img\b[^>]*\bsrc="([^"]+)"', text)
            for link in links:
                with self.subTest(document=name, link=link):
                    url = urlsplit(link)
                    if link.startswith(prefix):
                        target = unquote(urlsplit(link[len(prefix):]).path)
                        self.assertIn(target, names)
                    elif not url.scheme and not url.netloc and url.path:
                        target = posixpath.normpath(posixpath.join(posixpath.dirname(name), unquote(url.path)))
                        self.assertIn(target, files)

    def test_portable_guide_links(self):
        included = {"README.md", "docs/rooms.md", "extras/browser-chat/README.md"}
        archived = included | {"go.mod", ".github/workflows/check.yml", "proto/测试 page.md"}
        original = (
            "[首页](../README.md) [扩展](../extras/browser-chat/README.md#install) "
            "[站点](https://example.org/../file) [帮助](rooms.md)\n"
            "[源码](../go.mod#L5) [工作流](../.github/workflows/check.yml) "
            "[例子](../proto/测试%20page.md?plain=1#example)"
        )
        result = portable.guide_links("docs/build.md", original.encode(), included, archived, SHA).decode()
        prefix = f"{portable.REPOSITORY}/blob/{SHA}/"
        self.assertEqual(result.splitlines()[0], original.splitlines()[0])
        self.assertEqual(result.splitlines()[1],
                         f"[源码]({prefix}go.mod#L5) [工作流]({prefix}.github/workflows/check.yml) "
                         f"[例子]({prefix}proto/%E6%B5%8B%E8%AF%95%20page.md?plain=1#example)")
        for path in ("../missing.go", "../../go.mod"):
            with self.assertRaisesRegex(ValueError, "broken local link"):
                portable.guide_links("docs/build.md", f"[test]({path})".encode(), included, archived, SHA)

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.files = {"LICENSE": b"license", "notices.txt": b"notice", "test.cmd": b"run"}
        self.path = self.folder / "test.zip"

    def write(self, files):
        with contextlib.redirect_stdout(io.StringIO()):
            portable.write_bundle(files, self.path)
        return self.path.read_bytes()

    def test_reproducible_and_bound_to_source(self):
        data = self.write(self.files)
        self.assertEqual(data, self.write(dict(reversed(list(self.files.items())))))
        for changed in ({"LICENSE": b"changed"}, {"report.json": b"private"}, {"test.cmd": b"other"}):
            self.write({**self.files, **changed})
            with self.assertRaises(ValueError):
                portable.verify_bundle(self.path, self.files)
        with self.assertRaises(ValueError):
            self.write({**self.files, "license": b""})
        with self.assertRaises(ValueError):
            self.write({"../other": b""})

    def test_archive_ignores_desktop_timezone_and_local_crlf(self):
        commit = portable.git("rev-parse", "HEAD").decode("ascii").strip()
        archives = []
        for tz, crlf in (("JST-9", "true"), ("PST8", "false")):
            env = {"TZ": tz, "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "core.autocrlf",
                   "GIT_CONFIG_VALUE_0": crlf}
            # source_archive passes its own environment to Git. Replacing the
            # mapping avoids losing empty inherited values on Windows when
            # patch.dict clears and restores the process environment.
            with mock.patch.object(os, "environ", {**os.environ, **env}):
                archives.append(portable.source_archive(commit))
        self.assertEqual(portable.digest(archives[0]), portable.digest(archives[1]))

    def test_allowlist_and_staging(self):
        data = self.write(self.files)
        (self.folder / "personal.txt").write_bytes(b"user")
        stage = self.folder / "stage"
        index = {"assets": {self.path.name: release.receipt(data)}}
        release.stage(self.folder, stage, index)
        self.assertEqual(set(release.verify_stage(stage, index)), {self.path.name, release.INDEX})
        with self.assertRaises(FileExistsError):
            release.stage(self.folder, stage, index)
        with self.assertRaises(ValueError):
            release.verify_stage(stage, {"assets": {}})
        (stage / "more").write_bytes(b"private")
        with self.assertRaises(ValueError):
            release.verify_stage(stage, index)
        self.path.write_bytes(data + b"edited")
        with self.assertRaises(ValueError):
            release.stage(self.folder, self.folder / "second", index)

    def test_compiled_revision_is_checked(self):
        with mock.patch("release_assets.subprocess.check_output", return_value=json.dumps({
                "Path": "github.com/yuhan2680/OBSMultiDanmakuPlugin/cmd/multistream", "GoVersion": "go1.26.12",
                "Main": {"Version": "v1"}, "Settings": [{"Key": k, "Value": v} for k, v in {
                    "GOOS": "darwin", "GOARCH": "arm64", "CGO_ENABLED": "0", "-trimpath": "true",
                    "vcs": "git", "vcs.modified": "false", "vcs.time": "date", "vcs.revision": SHA}.items()]
        })):
            for commit in (SHA, "a" * 40):
                with self.subTest(commit=commit):
                    with contextlib.nullcontext() if commit == SHA else self.assertRaises(ValueError):
                        release.check_binary(self.path, "darwin", "arm64", commit, "go1.26.12",
                                             {"version": "v1", "source_date": "date"})

    def test_machines(self):
        for system, header in [("darwin", struct.pack("<II", 0xfeedfacf, 0x01000007)),
                               ("linux", b"\x7fELF\x02\x01" + bytes(12) + b"\x3e\x00"),
                               ("windows", b"MZ" + bytes(58) + struct.pack("<I", 64) + b"PE\0\0\x64\x86")]:
            for arch in ("amd64", "arm64"):
                meta = {"schema": "multistream.release/v1", "service": "multistream", "commit": SHA, "dirty": False,
                        "builder": {"go_version": "go1.26.12"}, "target": {"os": system, "arch": arch},
                        "artifact": {"name": "file", **release.receipt(header)}}
                with self.subTest(system=system, arch=arch):
                    with contextlib.nullcontext() if arch == "amd64" else self.assertRaises(ValueError):
                        portable.verify_program(header, json.dumps(meta), "file", arch, SHA, "go1.26.12", system)


class Upload(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        data = {release.INDEX: b"manifest", "a.zip": b"zip", "b": b"app"}
        self.assets = {name: release.receipt(value) for name, value in data.items()}
        for name, value in data.items():
            (self.folder / name).write_bytes(value)
        self.endpoint = f"/repos/{REPO}/releases/123"
        self.target = {"id": 123, "tag_name": "v1", "draft": False,
                       "upload_url": "https://uploads.github.com" + self.endpoint + "/assets{?name,label}"}
        self.event = self.folder / "event.json"
        self.event.write_text(json.dumps({"action": "published", "release": self.target,
                                         "repository": {"full_name": REPO}}))
        self.env = {"GITHUB_ACTIONS": "true", "GITHUB_EVENT_NAME": "release", "GITHUB_SHA": SHA,
                    "GITHUB_REPOSITORY": REPO, "GITHUB_EVENT_PATH": str(self.event), "GITHUB_REF": "refs/tags/v1"}
        self.sha = SHA
        self.remote = [asset(f"other-{i}", b"user") for i in range(100)] + [asset("a.zip", b"zip")]
        self.uploads = []
        self.hide = False

    def fetch(self, path, data=None):
        if path == self.endpoint:
            return self.target
        if path == f"/repos/{REPO}/commits/tags/v1":
            return {"sha": self.sha}
        if data is None:
            self.assertIn("/assets?per_page=100&page=", path)
            offset = 100 * (int(path.rsplit("=", 1)[-1]) - 1)
            return self.remote[offset:offset + 100]
        self.assertTrue(path.startswith(self.endpoint + "/assets?name="))
        name = path.split("=")[-1]
        self.uploads.append(name)
        result = asset(name, data)
        if not self.hide:
            self.remote.append(result)
        return result

    def simulate(self):
        with mock.patch.object(os, "environ", dict(self.env)), contextlib.redirect_stdout(io.StringIO()):
            publish(self.folder, SHA, self.assets, fetch=self.fetch)

    def test_paginated_retry_and_no_overwrites(self):
        self.simulate()
        self.simulate()
        self.assertEqual(self.uploads, ["b", release.INDEX])
        self.assertEqual(len(self.remote), 103)

    def test_previous_upload_is_not_deleted(self):
        for change in ({"size": 0}, {"state": "starter"}, {"name": "A.ZIP"}, {"digest": None},
                       {"digest": "sha256:" + "0" * 64}):
            self.remote[-1] = {**asset("a.zip", b"zip"), **change}
            with self.assertRaises(ValueError):
                self.simulate()
        self.assertFalse(self.uploads)
        with self.assertRaises(ValueError):
            missing(self.assets, [asset("b", b"app")] * 2)

    def test_wrong_tag_and_changed_event(self):
        self.sha = "e" * 40
        with self.assertRaises(ValueError):
            self.simulate()
        self.sha = SHA
        self.env["GITHUB_EVENT_NAME"] = "push"
        with self.assertRaises(ValueError):
            self.simulate()
        self.env["GITHUB_EVENT_NAME"] = "release"
        self.target["upload_url"] = "https://example.invalid"
        with self.assertRaises(ValueError):
            self.simulate()
        self.assertFalse(self.uploads)

    def test_last_minute_local_change_and_incomplete_remote(self):
        (self.folder / "b").write_bytes(b"tampered")
        with self.assertRaises(ValueError):
            self.simulate()
        self.assertFalse(self.uploads)
        (self.folder / "b").write_bytes(b"app")
        self.hide = True
        with self.assertRaises(ValueError):
            self.simulate()


if __name__ == "__main__":
    unittest.main()
