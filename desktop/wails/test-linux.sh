#!/bin/bash
# Run only in the CI runner's disposable D-Bus session, keyring and X display.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true ]]
printf '%s' "$(openssl rand -hex 24)" | gnome-keyring-daemon --unlock --components=secrets
(cd desktop/wails && go test -v -mod=readonly -tags desktop,production,webkit2_41 .)
owhome &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
for i in {1..15}; do
  sleep 3
  kill -0 "$pid"
  import -window root release/linux-startup.png
  words=$(tesseract release/linux-startup.png stdout -l rus --psm 11 2>/dev/null)
  if grep -qi 'Подключить роутер' <<< "$words"; then
    echo "The installed app rendered the SSH connection form."
    exit 0
  fi
done
echo "$words"
exit 1
