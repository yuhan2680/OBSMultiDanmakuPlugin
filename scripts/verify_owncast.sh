#!/usr/bin/env bash
# Linux CI only. The downloaded server runs unprivileged, with no external
# route, no inherited secrets and no shared settings or publishing targets.
set -euo pipefail
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 --max-time 90 \
  https://github.com/owncast/owncast/releases/download/v0.3.0/owncast-0.3.0-linux-64bit.zip \
  -o "$work/server.zip"
echo "8753c12ce58b7d1120c815e49d19f8fd3cc1a53dc8e0abb581e212694ca670d8  $work/server.zip" | sha256sum -c -
unzip -p "$work/server.zip" owncast > "$work/owncast"
chmod 700 "$work/owncast"
go test -tags owncastfixture -c -o "$work/check" ./internal/app
cat > "$work/run.sh" <<'RUN'
set -euo pipefail
cd "$HOME"
[[ "$(ls /sys/class/net)" == lo ]] || [[ "$(ip -o link | wc -l)" == 1 ]]
export MULTISTREAM_OWNCAST_FIXTURE="Oc9!$(openssl rand -hex 24)"
mkdir -p data/emoji
# A single synthetic PNG keeps this test independent of bundled artwork.
printf %s 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=' | base64 --decode > data/emoji/mdfixture.png
./owncast -webserverip 127.0.0.1 -webserverport 19867 \
  -adminpassword "$MULTISTREAM_OWNCAST_FIXTURE" -streamkey "$(openssl rand -hex 24)" \
  >server.log 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" || true' EXIT
for i in {1..100}; do
  if curl -fs --max-time 1 http://127.0.0.1:19867/api/config >/dev/null; then
    ./check -test.run '^TestOwncastServer$' -test.v -test.timeout 50s
    exit 0
  fi
  kill -0 "$pid" || { echo "Owncast exited before startup"; exit 1; }
  sleep .2
done
echo "Owncast did not start"
exit 1
RUN
sudo unshare --net -- bash -eu -c '
  ip link set lo up
  exec runuser -u "$1" -- env -i HOME="$2" PATH=/usr/bin:/bin bash "$2/run.sh"
' isolated "$(id -un)" "$work"
