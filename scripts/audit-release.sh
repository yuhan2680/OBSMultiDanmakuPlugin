#!/usr/bin/env bash
# Run in the project's Ubuntu CI jobs before checking the release artifacts.
set -euo pipefail
export GOWORK=off
tools="$(mktemp -d)"
trap 'rm -f "$tools/govulncheck"; rmdir "$tools"' EXIT
GOBIN="$tools" go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
"$tools/govulncheck" ./...
export GOTOOLCHAIN
GOTOOLCHAIN="$(python3 -c 'import json; print(json.load(open("scripts/release-versions.json"))["go"])')"
go mod tidy -diff
go mod verify
python3 -B scripts/notices.py --all-modules
python3 -B scripts/notices_test.py
git diff --exit-code -- go.mod go.sum scripts/license-review.json internal/localui/notices.txt internal/localui/sbom.json
"$tools/govulncheck" -version
for system in windows linux darwin; do
    for arch in amd64 arm64; do
        echo "Checking $system/$arch with $GOTOOLCHAIN"
        GOOS="$system" GOARCH="$arch" CGO_ENABLED=0 "$tools/govulncheck" ./cmd/multistream ./cmd/partner
    done
done
