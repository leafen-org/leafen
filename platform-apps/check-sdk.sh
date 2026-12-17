#!/bin/sh
# Each app's worker/host.go and ui/leafen.js are copies of the app platform's
# SDK (sdk/platform): this says which app's copy isn't the SDK's now.
#   sh platform-apps/check-sdk.sh [app …]   (every app if none is named)
set -eu
root="$(cd "$(dirname "$0")/.." && pwd)"
apps="$*"
[ -n "$apps" ] || apps="$(cd "$root/platform-apps" && for each in */; do printf '%s ' "${each%/}"; done)"
stale=0
for app in $apps; do
  for pair in "worker/host.go:worker/host.go.txt" "ui/leafen.js:ui/leafen.js"; do
    copy="$root/platform-apps/$app/${pair%%:*}" sdk="$root/sdk/platform/${pair#*:}"
    if [ -f "$copy" ] && ! cmp -s "$copy" "$sdk"; then
      echo "platform-apps/$app/${pair%%:*} isn't the SDK's sdk/platform/${pair#*:}: copy it again" >&2
      stale=1
    fi
  done
done
exit "$stale"
