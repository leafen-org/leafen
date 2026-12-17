// An Office file's parts read from its ZIP and written back in it, through
// JSZip. What packs and unpacks a part is the browser's own, beside the
// page's work, where it has it: a big workbook's sheet alone is tens of
// megabytes, and JSZip's does it on the page, between what the person does.

import { script } from "./light.js";

export async function zipped(bytes) {
  if (!globalThis.JSZip) await script("jszip-3.10.2/jszip.min.js");
  return globalThis.JSZip.loadAsync(await bytes);
}

const through = async (bytes, stream) => new Uint8Array(await new Response(new Blob([bytes]).stream().pipeThrough(stream)).arrayBuffer());
/** The browser's own packer or unpacker, or null where it has none for a ZIP's parts. */
const native = (name) => {
  try {
    return new globalThis[name]("deflate-raw");
  } catch {
    return null;
  }
};
const DEFLATED = "\x08\x00";

/** A part's bytes, or null where the file has no such part. */
export async function bytesOf(zip, name) {
  const entry = zip.file(name);
  if (!entry) return null;
  const { compression, compressedContent } = entry._data ?? {};
  const unpack = compression?.magic === DEFLATED && compressedContent ? native("DecompressionStream") : null;
  return unpack ? through(compressedContent, unpack) : entry.async("uint8array");
}

const crcTable = Int32Array.from({ length: 256 }, (_, n) => {
  for (let bit = 0; bit < 8; bit++) n = n & 1 ? 0xedb88320 ^ (n >>> 1) : n >>> 1;
  return n;
});
function crc32(bytes) {
  let crc = -1;
  for (let at = 0; at < bytes.length; at++) crc = crcTable[(crc ^ bytes[at]) & 255] ^ (crc >>> 8);
  return ~crc;
}

/**
 * Puts a part in the ZIP in place of the one it has, packed already where the
 * browser packs — as JSZip keeps a part it read, which it writes as it is —
 * else for JSZip to pack as it writes.
 */
async function put(zip, name, content) {
  const read = Object.values(zip.files).find((entry) => entry._data?.compression?.magic === DEFLATED)?._data;
  const bytes = typeof content === "string" ? new TextEncoder().encode(content) : content;
  const pack = read?.compressedContent ? native("CompressionStream") : null;
  zip.file(name, bytes, { createFolders: false });
  if (!pack) return;
  const packed = await through(bytes, pack);
  zip.file(name)._data = Object.assign(Object.create(Object.getPrototypeOf(read)),
    { compressedSize: packed.length, uncompressedSize: bytes.length, crc32: crc32(bytes), compression: read.compression, compressedContent: packed });
}

/** The ZIP's bytes with `parts` in it, by their names. Each other part stays as it was packed. */
export async function written(zip, parts) {
  for (const [name, content] of parts) await put(zip, name, content);
  // The pictures the engines store unpacked stay stored, the same bytes for the drive's pieces
  // from one save to the next.
  for (const entry of Object.values(zip.files)) {
    if (entry.dir) continue;
    entry.options.compression = parts.has(entry.name) || entry._data?.compression?.magic !== "\x00\x00" ? "DEFLATE" : "STORE";
  }
  return zip.generateAsync({ type: "uint8array", compression: "DEFLATE", compressionOptions: { level: 6 } });
}
