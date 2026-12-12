"""Upload only missing, verified files for a previously published GitHub Release."""
from __future__ import annotations

import http.client
import json
import os
from pathlib import Path
import re
from urllib.parse import quote

from package_portable import require
from release_assets import INDEX, read_file, receipt


def github(path: str, data: bytes | None = None):
    # Never follow a redirect with the workflow's bearer token.
    host = "api.github.com" if data is None else "uploads.github.com"
    headers = {"Authorization": "Bearer " + os.environ["GH_TOKEN"], "Accept": "application/vnd.github+json",
               "User-Agent": "MultiDanmaku-release", "Content-Type": "application/octet-stream"}
    connection = http.client.HTTPSConnection(host, timeout=120)
    try:
        connection.request("GET" if data is None else "POST", path, body=data, headers=headers)
        response = connection.getresponse()
        if response.status != (200 if data is None else 201):
            raise RuntimeError(f"GitHub returned HTTP {response.status}. Check the release before retrying.")
        return json.load(response)
    finally:
        connection.close()


def missing(assets: dict, remote: list) -> list[str]:
    pending = dict(assets)
    names = {name.casefold(): name for name in assets}
    for item in remote:
        name = names.get(item["name"].casefold())
        if name is None:
            continue  # User attachments are out of scope.
        expected = pending.pop(name, None)
        require(expected is not None and item["name"] == name and item["state"] == "uploaded" and
                item["size"] == expected["bytes"] and item.get("digest") == "sha256:" + expected["sha256"],
                f"existing asset differs or is incomplete: {name}. No files will be overwritten.")
    # The index is the last file to appear on a new upload.
    return sorted(pending, key=lambda key: (key == INDEX, key))


def remote_assets(fetch, path: str) -> list:
    result = []
    for page in range(1, 12):
        chunk = fetch(f"{path}/assets?per_page=100&page={page}")
        require(isinstance(chunk, list), "invalid asset listing")
        result.extend(chunk)
        if len(chunk) < 100:
            return result
    raise ValueError("too many release attachments to verify")


def publish(folder: Path, commit: str, assets: dict, fetch=github) -> None:
    require(os.environ.get("GITHUB_ACTIONS") == "true" and os.environ.get("GITHUB_EVENT_NAME") == "release" and
            os.environ.get("GITHUB_SHA") == commit, "only an exact GitHub Release event may upload")
    event = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_bytes())
    repo = os.environ["GITHUB_REPOSITORY"]
    release = event["release"]
    tag = release["tag_name"]
    require(event["action"] == "published" and event["repository"]["full_name"] == repo and
            re.fullmatch(r"[\w.-]+/[\w.-]+", repo) and type(release["id"]) is int and
            not release["draft"] and os.environ["GITHUB_REF"] == "refs/tags/" + tag,
            "wrong event, repository or release tag")
    root = f"/repos/{repo}"
    path = f"{root}/releases/{release['id']}"

    def check_target():
        current = fetch(path)
        require(current["id"] == release["id"] and not current["draft"] and current["tag_name"] == tag and
                current["upload_url"] == f"https://uploads.github.com{path}/assets{{?name,label}}",
                "the release changed or is not available")
        require(fetch(f"{root}/commits/tags/{quote(tag, safe='')}")["sha"] == commit, "release tag moved")

    check_target()
    todo = missing(assets, remote_assets(fetch, path))
    for name in todo:
        data = read_file(folder / name)
        require(receipt(data) == assets[name], f"asset changed before upload: {name}")
        response = fetch(f"{path}/assets?name={quote(name)}", data)
        require(not missing({name: assets[name]}, [response]), f"upload not confirmed: {name}")
        print(f"Uploaded and verified {name}", flush=True)
    check_target()
    require(not missing(assets, remote_assets(fetch, path)), "remote release is incomplete")
    print(f"Verified all {len(assets)} attachments ({len(todo)} new, {len(assets) - len(todo)} unchanged)")
