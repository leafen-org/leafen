// A service's build keeps its large WebAssembly zstd-compressed: each .wasm
// under assets/ is written as <name>.wasm.zst in its place, which the server
// answers at the .wasm's own address (internal/webscreens, by
// internal/keptzstd) — its bytes as they are to a browser that takes zstd,
// unpacked to one that doesn't. The executable, the desktop app and the
// image carry that much less: the messenger's camera backgrounds' runtime is
// 13.8 MB as it is and 2.8 MB kept. Compressed at level 19 with a window of
// at most 8 MB, the most a browser takes (RFC 9659), naming its size; each
// is unpacked again and compared before the .wasm goes.
import { readdirSync, readFileSync, statSync, unlinkSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { constants, zstdCompressSync, zstdDecompressSync } from "node:zlib";

/** What is kept so: WebAssembly of at least this many bytes (a small one gains too little). */
const LEAST = 256 * 1024;

/** Keeps a file zstd-compressed beside where it was, and takes the file away. */
export function keepZstd(file) {
  const content = readFileSync(file);
  const kept = zstdCompressSync(content, {
    pledgedSrcSize: content.length,
    params: { [constants.ZSTD_c_compressionLevel]: 19, [constants.ZSTD_c_windowLog]: 23, [constants.ZSTD_c_checksumFlag]: 1 },
  });
  if (!zstdDecompressSync(kept).equals(content)) throw new Error(`keptZstd: ${file} doesn't unpack to itself`);
  writeFileSync(`${file}.zst`, kept);
  unlinkSync(file);
}

/** The vite plugin: before the build's other steps read what it wrote (its build list, appFiles.mjs). */
export function keptZstd() {
  return {
    name: "leafen-kept-zstd",
    apply: "build",
    writeBundle: {
      order: "pre",
      sequential: true,
      handler(options) {
        if (!options.dir) return;
        const assets = resolve(options.dir, "assets");
        for (const name of readdirSync(assets)) {
          const file = resolve(assets, name);
          if (name.endsWith(".wasm") && statSync(file).size >= LEAST) keepZstd(file);
        }
      },
    },
  };
}
