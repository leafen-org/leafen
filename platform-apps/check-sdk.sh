#!/bin/sh
# Each app's worker/host.go, the host_*.go beside it and ui/leafen.js are copies of
# the app platform's SDK (sdk/platform): this says which app's copy isn't the SDK's now.
#   sh platform-apps/check-sdk.sh [app …]   (every app if none is named)
set -eu
root="$(cd "$(dirname "$0")/.." && pwd)"
apps="$*"
[ -n "$apps" ] || apps="$(cd "$root/platform-apps" && for each in */; do printf '%s ' "${each%/}"; done)"
stale=0
for app in $apps; do
  for sdk in "$root"/sdk/platform/worker/*.go.txt "$root/sdk/platform/ui/leafen.js"; do
    name="${sdk#"$root/sdk/platform/"}"
    copy="$root/platform-apps/$app/${name%.txt}"
    # An app with no worker of its own, or no screen, has none of that part's.
    [ -d "${copy%/*}" ] || continue
    if ! cmp -s "$copy" "$sdk"; then
      echo "platform-apps/$app/${name%.txt} isn't the SDK's sdk/platform/$name: copy it again" >&2
      stale=1
    fi
  done
done
exit "$stale"
