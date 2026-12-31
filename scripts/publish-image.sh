#!/bin/sh
# Builds Leafen's release image for amd64 and arm64 and pushes it to a
# registry as <image>:<version> and <image>:latest (docs/development.md,
# "Release builds"). A release's image is built, signed and pushed by the
# release image workflow (.github/workflows/release-image.yml) when its tag is
# pushed; this script is the way when that workflow can't run, and the image
# it pushes carries the same SBOM and provenance but no signature. The
# release is built with the leafen_release tag and the
# version, which trusts only the production signing keys: without them in
# internal/app/release_keys_production.go the image refuses to start. Pushing
# needs `docker login` to the registry first; nothing here holds a secret.
#
#   scripts/publish-image.sh [--version 0.1.0] [--image ghcr.io/leafen-org/leafen] [--source URL] [--no-latest] [--development] [--print]
#
# A release is built from the public repository's commit that its tag
# v<version> names, fetched from --source (https://github.com/leafen-org/leafen
# unless given), in a fresh checkout of that commit whose origin is that
# repository and whose files are that commit's alone. The image's provenance
# (the build attestation Docker adds, which names the checkout's origin and
# commit), its labels and the server's own build stamp (scripts/stamp-build.mjs)
# then all name the published source anyone can fetch, never the checkout the
# script is run from. Push the release's commit and tag before running it. The
# messenger, the drive and the office come into that checkout as anyone's do,
# by the commits it names (scripts/apps.sh), from beside --source: push those
# first too. All four commits must be on their repository's public main
# (scripts/release-commits.mjs), or nothing is built.
#
# The version defaults to web/package.json's, without a pre-release.
# --development builds this checkout as it is, with the messenger, the drive
# and the office as they are in it, without the release tag, as a
# development build whose version names "dev" (1.0.2-dev unless given): to try
# the procedure on a local registry. Its provenance names no repository or
# commit. --print shows the build command without running it.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
image=ghcr.io/leafen-org/leafen
version=
latest=true
development=false
print_only=false
source_url=https://github.com/leafen-org/leafen

while [ "$#" -gt 0 ]; do
  case "$1" in
    --version)
      version=$2
      shift 2
      ;;
    --image)
      image=$2
      shift 2
      ;;
    --source)
      source_url=$2
      shift 2
      ;;
    --no-latest)
      latest=false
      shift
      ;;
    --development)
      development=true
      shift
      ;;
    --print)
      print_only=true
      shift
      ;;
    --help|-h)
      printf '%s\n' 'Usage: scripts/publish-image.sh [--version VERSION] [--image IMAGE] [--source URL] [--no-latest] [--development] [--print]'
      exit 0
      ;;
    *)
      printf '%s\n' "Unknown option: $1" >&2
      exit 2
      ;;
  esac
done

if [ -z "$version" ]; then
  version=$(sed -n 's/^  "version": "\([0-9]*\.[0-9]*\.[0-9]*\).*",$/\1/p' "$root/web/package.json")
  [ -n "$version" ] || { printf '%s\n' 'web/package.json names no version; give --version.' >&2; exit 2; }
  if [ "$development" = true ]; then
    version="$version-dev"
  fi
fi

if [ "$development" = true ]; then
  build_tags=
  case "$version" in
    *-*dev*) ;;
    *)
      printf '%s\n' "A development build's version names \"dev\" (0.1.0-dev.1), not $version: it would refuse to start." >&2
      exit 2
      ;;
  esac
else
  build_tags=leafen_release
fi

work=
cleanup() {
  if [ -n "$work" ]; then
    rm -rf "${work:?}"
  fi
}
trap cleanup EXIT
trap 'exit 130' INT TERM

commit=
if [ "$development" = true ]; then
  context=$root
  # Docker's build attestation would name this checkout's origin and commit,
  # which needn't be published.
  BUILDX_GIT_INFO=0
  export BUILDX_GIT_INFO
else
  tag=v$version
  if ! git -C "$root" fetch --quiet --no-tags "$source_url" "refs/tags/$tag"; then
    printf '%s\n' "$source_url has no tag $tag: push the release's commit and tag it first." >&2
    exit 2
  fi
  commit=$(git -C "$root" rev-parse --verify 'FETCH_HEAD^{commit}')
  context=
fi

set -- --platform linux/amd64,linux/arm64 \
  --build-arg "LEAFEN_BUILD_TAGS=$build_tags" \
  --build-arg "LEAFEN_VERSION=$version" \
  --label "org.opencontainers.image.version=$version" \
  --label "org.opencontainers.image.source=$source_url" \
  --annotation "index:org.opencontainers.image.source=$source_url" \
  --annotation "index:org.opencontainers.image.licenses=AGPL-3.0-only"
if [ -n "$commit" ]; then
  # As the release image workflow attests a release: each platform's SBOM
  # (BuildKit's scanner, an image it pulls) and the full provenance.
  set -- "$@" \
    --label "org.opencontainers.image.revision=$commit" \
    --annotation "index:org.opencontainers.image.revision=$commit" \
    --provenance mode=max \
    --sbom true
fi
set -- "$@" --tag "$image:$version"
if [ "$latest" = true ]; then
  set -- "$@" --tag "$image:latest"
fi
set -- "$@" --push

if [ "$print_only" = true ]; then
  printf 'docker buildx build'
  printf ' %s' "$@"
  printf ' %s\n' "${context:-<a checkout of $source_url at $commit ($tag)>}"
  exit 0
fi

if [ -n "$commit" ]; then
  # The checkout borrows this repository's objects, which the fetch above
  # gave the commit and its history, and holds no other branch or tag.
  work=$(mktemp -d "${TMPDIR:-/tmp}/leafen-image.XXXXXX")
  context=$work/leafen
  git -c init.defaultBranch=main init --quiet "$context"
  printf '%s\n' "$(git -C "$root" rev-parse --path-format=absolute --git-common-dir)/objects" > "$context/.git/objects/info/alternates"
  git -C "$context" remote add origin "$source_url"
  git -C "$context" -c advice.detachedHead=false checkout --quiet --detach "$commit"
  git -C "$context" fetch --quiet origin '+refs/heads/main:refs/remotes/origin/main'
  # A release from before they were repositories of their own holds them itself.
  if [ -f "$context/APP_COMMITS" ]; then
    LEAFEN_APPS_FROM="${source_url%/*}" sh "$context/scripts/apps.sh" --history >&2
  fi
fi
# The server says what build it is and what changed since the one before it
# (internal/app/server_build.go): a release, its public commit and that
# commit's public history; a development build, this checkout's HEAD.
if [ -n "$commit" ] && [ -f "$context/APP_COMMITS" ]; then
  node "$context/scripts/stamp-build.mjs" --release --public-at "${source_url%/*}" >&2
else
  node "$context/scripts/stamp-build.mjs" >&2
fi

printf '%s\n' "Building $image:$version${build_tags:+ ($build_tags)}${commit:+ from $source_url $commit} for linux/amd64 and linux/arm64 and pushing it." >&2
docker buildx build "$@" "$context"
docker buildx imagetools inspect "$image:$version"
