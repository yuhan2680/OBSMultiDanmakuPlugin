#!/usr/bin/env bash
# Give xdg-open a clean XDG desktop with a real browser, independent of
# preinstalled MIME defaults, keyring prompts or a runner's first-run profile.
set -euo pipefail
desktop=$(mktemp -d)
cleanup() {
  local rc=$?
  pkill -f -- "--user-data-dir=$desktop/chrome" 2>/dev/null || true
  for _ in 1 2 3 4 5; do
    rm -rf -- "$desktop" 2>/dev/null && break
    sleep 0.2
  done
  rm -rf -- "$desktop" || true
  exit "$rc"
}
trap cleanup EXIT
export XDG_CONFIG_HOME="$desktop/config" XDG_DATA_HOME="$desktop/data"
export XDG_CURRENT_DESKTOP=X-Generic
export MULTISTREAM_BROWSER_DIR="$desktop" MULTISTREAM_TEST_SYSTEM_BROWSER=1
export BROWSER="$desktop/browser"
mkdir -p "$XDG_CONFIG_HOME" "$XDG_DATA_HOME/applications"
cat > "$BROWSER" <<'SH'
#!/bin/sh
exec google-chrome --no-first-run --no-default-browser-check --password-store=basic \
  --disable-background-networking --user-data-dir="$MULTISTREAM_BROWSER_DIR/chrome" \
  "$1" >"$MULTISTREAM_BROWSER_DIR/chrome.log" 2>&1
SH
chmod 700 "$BROWSER"
cat > "$XDG_DATA_HOME/applications/multistream-browser.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Isolated acceptance browser
Exec=$BROWSER %u
MimeType=x-scheme-handler/http;
EOF
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'EOF'
[Default Applications]
x-scheme-handler/http=multistream-browser.desktop;
EOF
echo "HTTP handler: $(xdg-mime query default x-scheme-handler/http)"
if ! dbus-run-session -- xvfb-run -a go test -v -count=1 -run '^TestSystemBrowserRoundTrip$' ./cmd/multistream; then
  if [[ -f "$desktop/chrome.log" ]]; then
    tail -n 12 "$desktop/chrome.log"
  else
    echo 'The XDG dispatcher did not call the registered browser.'
  fi
  exit 1
fi
