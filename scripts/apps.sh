#!/bin/sh
# Brings in the messenger, the drive and the office: repositories of their
# own that Leafen is built with, each in the folder of its name here. Which
# commit of each goes with this Leafen is in APP_COMMITS, and nowhere else.
# Run it once after cloning Leafen, before the first build. A release's source
# file (leafen-<version>-source.tar.gz) has the three in it already, each with
# the commit it is of in its .source-commit: where that is the one APP_COMMITS
# names, there is nothing to fetch.
#
#   scripts/apps.sh            fetch the ones that aren't here; one that is here stays as it is
#   scripts/apps.sh --history  and fetch their whole history and their public main, which a release's commits are held
#                              to and its build stamp lists (scripts/release-commits.mjs, scripts/stamp-build.mjs)
#   scripts/apps.sh --update   and check out the commits named in APP_COMMITS, where nothing uncommitted is in the way
#   scripts/apps.sh --check    change nothing; end 1 unless all three are here as APP_COMMITS names them
#
# It ends 1 when one can't be fetched, which running it again takes up.
# LEAFEN_APPS_FROM names another place to fetch them from: an address or a
# folder that holds the three by their names. Each remembers where it came
# from as its remote "origin".
set -eu
cd "$(dirname "$0")/.."
how=${1:-}
case "$how" in ''|--history|--update|--check) ;; *) echo "usage: scripts/apps.sh [--history|--update|--check]" >&2; exit 2 ;; esac
from=${LEAFEN_APPS_FROM:-https://github.com/leafen-org}
shallow() { [ "$(git -C "$1" rev-parse --is-shallow-repository)" = true ]; }
head_of() { git -C "$1" rev-parse -q --verify 'HEAD^{commit}' 2>/dev/null || true; }
fetch() { # <app> <commit> [<option>…]
  name=$1 wanted=$2; shift 2
  git -C "$name" fetch -q "$@" "$from/$name" "$wanted" || { echo "$name: its commit $wanted couldn't be fetched from $from/$name" >&2; exit 1; }
}
remote_of() { # <app>: its remote of the address it is fetched from, made where there is none
  name=$(git -C "$1" config --get-regexp '^remote\..*\.url$' | awk -v url="$from/$1" '$2 == url || $2 == url ".git" { sub(/^remote\./, "", $1); sub(/\.url$/, "", $1); print $1; exit }')
  if [ -z "$name" ]; then
    name=origin; ! git -C "$1" config remote.origin.url >/dev/null || name=public
    git -C "$1" remote add "$name" "$from/$1"
  fi
  echo "$name"
}
whole() { # <app> <the commit it is at>
  remote=$(remote_of "$1")
  main="+refs/heads/main:refs/remotes/$remote/main"
  # What a shallow history leaves out is before the commit, which needn't be on the main.
  if shallow "$1"; then git -C "$1" fetch -q --unshallow "$remote" "$main" "$2"; else git -C "$1" fetch -q "$remote" "$main"; fi ||
    { echo "$1: its history and its public main couldn't be fetched from $from/$1" >&2; exit 1; }
}
packed() { [ ! -e "$1/.git" ] && [ -f "$1/.source-commit" ] && [ "$(cat "$1/.source-commit")" = "$2" ]; } # <app> <commit>
bring() { # <app> <commit>
  # The commit alone, but where the whole history is: that would be cut off there.
  if ! git -C "$1" cat-file -e "$2^{commit}" 2>/dev/null; then
    if [ -z "$(head_of "$1")" ] || shallow "$1"; then fetch "$1" "$2" --depth 1; else fetch "$1" "$2"; fi
  fi
  git -C "$1" checkout -q --detach "$2"
}
status=0
while read -r app commit; do
  case "$app" in ''|'#'*) continue ;; esac
  if packed "$app" "$commit"; then
    if [ "$how" = --history ]; then echo "$app came in a release's source file, which has no history: clone Leafen for that" >&2; status=1; continue; fi
    echo "$app $commit"; continue
  fi
  at=
  [ ! -e "$app/.git" ] || at=$(head_of "$app")
  if [ -z "$at" ]; then
    if [ "$how" = --check ]; then echo "$app isn't here: run sh scripts/apps.sh" >&2; status=1; continue; fi
    if [ ! -e "$app/.git" ] && [ -e "$app" ] && [ -n "$(ls -A "$app")" ]; then echo "$app/ is here and is no repository: move it away first" >&2; exit 1; fi
    git init -q "$app"
    remote_of "$app" >/dev/null
    bring "$app" "$commit"
    at=$commit
  fi
  [ "$how" != --history ] || whole "$app" "$at"
  changed=$(git -C "$app" status --porcelain --untracked-files=no)
  if [ "$at" = "$commit" ] && { [ "$how" != --check ] || [ -z "$changed" ]; }; then echo "$app $commit"; continue; fi
  if [ "$how" = --check ]; then
    if [ "$at" = "$commit" ]; then echo "$app has changes that aren't committed" >&2; else echo "$app is at $at, and APP_COMMITS names $commit" >&2; fi
    status=1
  elif [ "$how" = --update ] && [ -z "$changed" ]; then
    bring "$app" "$commit"
    echo "$app $commit"
  else
    echo "$app stays at $at$([ -z "$changed" ] || echo ' with changes'); APP_COMMITS names $commit"
    [ "$how" != --update ] || status=1
  fi
done <APP_COMMITS
exit $status
