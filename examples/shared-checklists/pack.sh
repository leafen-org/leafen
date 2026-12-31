#!/bin/sh
# Builds the example and packs it: sh examples/shared-checklists/pack.sh <out.zip>
# It takes the SDK's files as they are in this source (sdk/platform); an app of
# your own keeps its copies, as `leafen app init` writes them.
set -eu
app="$(cd "$(dirname "$0")" && pwd)"
sdk="$app/../../sdk/platform"
case "${1:?name the package to make}" in /*) out="$1" ;; *) out="$PWD/$1" ;; esac
work="$(mktemp -d)"
trap 'rm -rf "${work:?}"' EXIT
mkdir -p "$work/worker" "$work/app/workers"
cp "$app"/worker/* "$work/worker/"
for file in "$sdk"/worker/*.go.txt; do cp "$file" "$work/worker/$(basename "$file" .txt)"; done
(cd "$work/worker" && GOOS=wasip1 GOARCH=wasm GOWORK=off go build -trimpath -buildvcs=false -ldflags="-s -w" -buildmode=c-shared -o "$work/app/workers/main.wasm" .)
cp -R "$app/ui" "$work/app/ui"
cp "$sdk/ui/leafen.js" "$work/app/ui/leafen.js"
node -e '
const { readFileSync, readdirSync, writeFileSync } = require("node:fs");
const [app, to] = process.argv.slice(1), manifest = JSON.parse(readFileSync(app + "/leafen-service-app.json", "utf8"));
const steps = readdirSync(app + "/data").filter((name) => name.endsWith(".sql")).sort((a, b) => parseInt(a) - parseInt(b));
manifest.storage = { migrations: steps.map((name) => readFileSync(app + "/data/" + name, "utf8")) };
writeFileSync(to, JSON.stringify(manifest, null, 2) + "\n");
' "$app" "$work/app/leafen-service-app.json"
rm -f "${out:?}"
(cd "$work/app" && zip -q -r -X "$out" leafen-service-app.json ui workers)
echo "$out"
