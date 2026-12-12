#!/usr/bin/env bash
# Install only a reviewed release in this job's temporary directory.
set -euo pipefail
ext=''
case "$RUNNER_OS" in
  Linux)   os=linux ;;
  macOS)   os=darwin ;;
  Windows) os=windows; ext='.exe' ;;
  *) echo "Unsupported OS: $RUNNER_OS" >&2; exit 1 ;;
esac
case "$RUNNER_ARCH" in
  X64)   arch=amd64 ;;
  ARM64) arch=arm64 ;;
  *) echo "Unsupported architecture: $RUNNER_ARCH" >&2; exit 1 ;;
esac
asset="hoshi-$os-$arch$ext"
pins=scripts/release-versions.json
version="$(jq -er '.hoshi.version' "$pins" | tr -d '\r')"
expected="$(jq -er --arg asset "$asset" '.hoshi.sha256[$asset]' "$pins" | tr -d '\r')"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ && "$expected" =~ ^[0-9a-f]{64}$ ]]
bin_dir="$RUNNER_TEMP/hoshi/bin"
mkdir -p "$bin_dir"
bin_path="$bin_dir/hoshi$ext"
curl --fail --silent --show-error --location --proto '=https' --retry 3 --max-time 120 \
  "https://github.com/Hoshivel/hoshi-build/releases/download/$version/$asset" -o "$bin_path.tmp"
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum < "$bin_path.tmp" | awk '{print $1}')"
else
  actual="$(shasum -a 256 < "$bin_path.tmp" | awk '{print $1}')"
fi
if [[ "$actual" != "$expected" ]]; then
  echo "SHA-256 mismatch for $asset $version" >&2
  exit 1
fi
mv "$bin_path.tmp" "$bin_path"
chmod +x "$bin_path"
if command -v cygpath >/dev/null 2>&1; then
  cygpath -w "$bin_dir" >> "$GITHUB_PATH"
else
  echo "$bin_dir" >> "$GITHUB_PATH"
fi
echo "Verified $asset $version $actual"
