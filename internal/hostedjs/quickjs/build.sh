#!/bin/sh
# Builds quickjs.wasm, the engine hostedjs runs, from quickjs-ng's source and
# hosted.c. It is kept in the source as built, so a build of Leafen needs
# neither tool; build it again when either changes:
#
#   WASI_SDK=<wasi-sdk-35.0> QUICKJS=<quickjs-ng at the commit below> sh build.sh [--check]
#
# wasi-sdk 35 is WebAssembly/wasi-sdk's release wasi-sdk-35 on GitHub. The
# same two give the same bytes on any system; with --check nothing is
# written, and it fails where quickjs.wasm isn't what they make.
set -eu
COMMIT=d7215b0ad3fc2c562e8317fd9bca058fd4863804 # quickjs-ng v0.18.0
here=$(cd "$(dirname "$0")" && pwd)
: "${WASI_SDK:?the folder of wasi-sdk 35}" "${QUICKJS:?the folder of the quickjs-ng source}"
case $("$WASI_SDK/bin/clang" --version) in
*"clang version 23.1.6-wasi-sdk"*) ;;
*) echo "build.sh: $WASI_SDK isn't wasi-sdk 35" >&2; exit 1 ;;
esac
[ "$(git -C "$QUICKJS" rev-parse HEAD)" = "$COMMIT" ] && [ -z "$(git -C "$QUICKJS" status --porcelain)" ] || {
	echo "build.sh: $QUICKJS isn't quickjs-ng at $COMMIT as it was released" >&2
	exit 1
}
made=$(mktemp)
trap 'rm -f "${made:?}"' EXIT
# -Os: each child compiles the engine before its first run, seconds on a small
# NAS, and a third less of them for a third less code; what most code does
# takes no longer.
# From QUICKJS itself and with no build path kept, so the bytes are the same wherever it is.
cd "$QUICKJS"
"$WASI_SDK/bin/clang" --target=wasm32-wasip1 -mexec-model=reactor -Os -std=gnu11 -w \
	-D_GNU_SOURCE -DNDEBUG -D_WASI_EMULATED_PROCESS_CLOCKS -D_WASI_EMULATED_SIGNAL -ffile-prefix-map="$here"=. -I. \
	-o "$made" "$here/hosted.c" quickjs.c libregexp.c libunicode.c dtoa.c \
	-Wl,-z,stack-size=2097152 -Wl,--strip-all -lwasi-emulated-process-clocks -lwasi-emulated-signal
if [ "${1:-}" = --check ]; then
	cmp "$made" "$here/quickjs.wasm"
else
	cp "$made" "$here/quickjs.wasm"
	chmod 644 "$here/quickjs.wasm"
fi
