#!/bin/sh
# Runs Leafen's published image (or --image's) as one container with a finite
# memory limit, the "leafen-data" volume and the "leafen-backups" volume its
# backups go to (/backups; docs/self-hosting.md, "Docker" and "Backup").
# --volume and --backups take another volume's name or a host folder's full path,
# whoever owns it: the container takes the folders mounted for it as it
# starts.
# The container runs on its own, and this window shows what opens Leafen
# once its server answers: the setup link on a new server (`leafen setup
# link`), as the one-line Compose install does.
set -eu

image=ghcr.io/leafen-org/leafen:latest
name=leafen
port=8090
volume=leafen-data
backups=leafen-backups
print_only=false

while [ "$#" -gt 0 ]; do
  case "$1" in
    --image)
      image=$2
      shift 2
      ;;
    --name)
      name=$2
      shift 2
      ;;
    --port)
      port=$2
      shift 2
      ;;
    --volume)
      volume=$2
      shift 2
      ;;
    --backups)
      backups=$2
      shift 2
      ;;
    --print)
      print_only=true
      shift
      ;;
    --help|-h)
      printf '%s\n' 'Usage: scripts/run-self-hosted.sh [--image IMAGE] [--name NAME] [--port PORT] [--volume VOLUME] [--backups VOLUME] [--print]'
      exit 0
      ;;
    *)
      printf '%s\n' "Unknown option: $1" >&2
      exit 2
      ;;
  esac
done

# docker run keeps any copy of the tag it has, so a latest pulled for an
# earlier install would start an old release: fetch the image as published
# first, as compose.yaml's pull_policy has Compose do. An image no registry
# gives now (offline, or built here) runs as this computer has it.
if [ "$print_only" = false ]; then
  if ! pull_error=$(docker pull --quiet "$image" 2>&1 >/dev/null); then
    if ! docker image inspect "$image" >/dev/null 2>&1; then
      printf '%s\n' "$pull_error" >&2
      exit 1
    fi
    printf '%s\n' "Leafen: $image wasn't fetched from a registry (offline, or built here); this computer's copy runs." >&2
  fi
fi

if [ "$print_only" = true ] && [ -n "${LEAFEN_MEMORY_LIMIT:-}" ]; then
  memory_limit=$LEAFEN_MEMORY_LIMIT
else
  if [ -n "${LEAFEN_MEMORY_LIMIT:-}" ]; then
    memory_limit=$(docker run --rm \
      -e "LEAFEN_MEMORY_LIMIT=$LEAFEN_MEMORY_LIMIT" \
      --entrypoint /usr/local/bin/leafen \
      "$image" memory-limit)
  else
    memory_limit=$(docker run --rm \
      --entrypoint /usr/local/bin/leafen \
      "$image" memory-limit)
  fi
fi

if [ -z "$memory_limit" ]; then
  printf '%s\n' 'Leafen memory policy returned an empty limit.' >&2
  exit 1
fi

# Pass the variable's name, so Docker inherits it without the access key
# appearing in process arguments or the printed command.
set --
cover_key_option=
if [ -n "${LEAFEN_UNSPLASH_ACCESS_KEY:-}" ]; then
  set -- --env LEAFEN_UNSPLASH_ACCESS_KEY
  cover_key_option=' --env LEAFEN_UNSPLASH_ACCESS_KEY'
fi

for variable in LEAFEN_PLACE_SEARCH_PROVIDER LEAFEN_PLACE_SEARCH_URL LEAFEN_PLACE_SEARCH_API_KEY LEAFEN_PLACE_SEARCH_API_KEY_ID LEAFEN_PLACE_SEARCH_DISABLED LEAFEN_SERVICES LEAFEN_CALLS_UDP_PORT LEAFEN_CALLS_PUBLIC_ADDRESS; do
  # Only these fixed environment names are expanded; their values never enter
  # command arguments or --print output.
  if printenv "$variable" >/dev/null 2>&1; then
    set -- "$@" --env "$variable"
    cover_key_option="$cover_key_option --env $variable"
  fi
done

# The one UDP port the messenger's calls come by is published with its own
# number: calls tell people that number (docs/self-hosting.md, "Calls from
# other networks"). What is no port is published by none, and the server says
# so once it runs.
calls_port=$(printf '%s' "${LEAFEN_CALLS_UDP_PORT:-}" | tr -d '[:space:]')
case $calls_port in
  '' | 0* | *[!0-9]* | ??????*) ;;
  *)
    if [ "$calls_port" -le 65535 ]; then
      set -- "$@" -p "$calls_port:$calls_port/udp"
      cover_key_option="$cover_key_option -p $calls_port:$calls_port/udp"
    fi
    ;;
esac

printf '%s\n' "Leafen memory policy: $memory_limit (hard and swap limits are equal)." >&2
if [ "$print_only" = true ]; then
  printf 'docker pull %s\n' "$image"
  printf 'docker run -d --name %s --restart unless-stopped --memory %s --memory-swap %s -p %s:8090 --env LEAFEN_PUBLISHED_PORT=%s -v %s:/data -v %s:/backups%s %s\n' \
    "$name" "$memory_limit" "$memory_limit" "$port" "$port" "$volume" "$backups" "$cover_key_option" "$image"
  printf 'docker exec %s leafen setup link\n' "$name"
  exit 0
fi

docker run -d \
  --name "$name" \
  --restart unless-stopped \
  --memory "$memory_limit" \
  --memory-swap "$memory_limit" \
  -p "$port:8090" \
  --env "LEAFEN_PUBLISHED_PORT=$port" \
  -v "$volume:/data" \
  -v "$backups:/backups" \
  "$@" \
  "$image" >/dev/null
exec docker exec "$name" leafen setup link
