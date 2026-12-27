#!/bin/bash
# Keep Linux programs outside Web/. The Mac helper only accepts the digest
# of the exact ARM64 program built alongside it.
set -euo pipefail
out="$1"
res="$(dirname "$out")/../Resources/Agents"
mkdir -p "$res"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
export CGO_ENABLED=0 GOARCH=arm64
GOOS=linux go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o "$stage/notify" ./cmd/notifier
gzip -nc "$stage/notify" > "$res/notify.gz"
hash=$(shasum -a 256 "$stage/notify" | cut -d' ' -f1)
web="${2:-}"
if [[ -z "$web" ]]; then
  pnpm exec vite build --base ./ --outDir "$stage/web"
  web="$stage/web"
fi
node tools/phone-assets.mjs "$web" "$res/notify.gz" "$hash" "$stage/embedded.go"
node -e 'process.stdout.write(JSON.stringify({Replace:{[process.argv[1]]:process.argv[2]}}))' "$PWD/cmd/mobile/embedded.go" "$stage/embedded.go" > "$stage/overlay.json"
GOOS=linux go build -overlay "$stage/overlay.json" -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o "$stage/panel" ./cmd/mobile
gzip -nc "$stage/panel" > "$res/panel.gz"
panel=$(shasum -a 256 "$stage/panel" | cut -d' ' -f1)
GOOS=darwin GOARCH="${HOST_GOARCH:-arm64}" go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X openwrt.home/native.notifierHash=$hash -X openwrt.home/native.panelHash=$panel" -o "$out" ./cmd/routerhost
