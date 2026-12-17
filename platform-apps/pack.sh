#!/bin/sh
# Builds an app's worker and packs the app: sh platform-apps/pack.sh <app> <out.zip>
set -eu
app="$(cd "$(dirname "$0")/${1:?name the app}" && pwd)"
case "${2:?name the package to make}" in /*) out="$2" ;; *) out="$PWD/$2" ;; esac
# Its copies of the SDK are the SDK's own, packed only while they are the same.
sh "$(dirname "$0")/check-sdk.sh" "$(basename "$app")"
work="$(mktemp -d)"
trap 'rm -rf "${work:?}"' EXIT
mkdir -p "$work/workers"
(cd "$app/worker" && GOOS=wasip1 GOARCH=wasm GOWORK=off go build -trimpath -buildvcs=false -ldflags="-s -w" -buildmode=c-shared -o "$work/workers/main.wasm" .)
# An app's data/*.sql are its migrations, in the order of their names.
node -e '
const { readFileSync, readdirSync, writeFileSync, existsSync } = require("node:fs");
const [app, to] = process.argv.slice(1), manifest = JSON.parse(readFileSync(app + "/leafen-service-app.json", "utf8"));
if (existsSync(app + "/data")) {
  const steps = readdirSync(app + "/data").filter((name) => name.endsWith(".sql")).sort((a, b) => parseInt(a) - parseInt(b));
  manifest.storage = { migrations: steps.map((name) => readFileSync(app + "/data/" + name, "utf8")) };
}
writeFileSync(to, JSON.stringify(manifest, null, 2) + "\n");
' "$app" "$work/leafen-service-app.json"
cp -R "$app/ui" "$work/ui"
rm -f "${out:?}"
(cd "$work" && zip -q -r -X "$out" leafen-service-app.json ui workers)
echo "$out"
