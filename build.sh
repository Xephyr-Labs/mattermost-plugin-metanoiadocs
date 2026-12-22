#!/usr/bin/env bash
# Makes dist/com.metanoiadocs.mattermost.tar.gz. Needs Go 1.26+ and Node 22+.
set -euo pipefail
cd "$(dirname "$0")"
id=com.metanoiadocs.mattermost; out=dist/$id
rm -rf dist && mkdir -p "$out"/{server,webapp}
cp plugin.json LICENSE "$out/"
for arch in amd64 arm64; do
  (cd server && CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags='-s -w' -o "../$out/server/plugin-linux-$arch" .)
done
[ -d webapp/node_modules ] || (cd webapp && npm ci)
(cd webapp && ./node_modules/.bin/tsc --noEmit && node build.mjs "../$out/webapp/main.js")
tar -C dist -czf "$out.tar.gz" "$id"
echo "$out.tar.gz"
