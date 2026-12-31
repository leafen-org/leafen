// An Office, OpenDocument or HWPX file is a ZIP: where its parts' bytes are,
// a part read from them, and a ZIP written of parts, some of them anew. The
// browser packs them (deflate).

const sums = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k += 1) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});
/** The bytes' CRC-32, as a ZIP's entries carry it. */
export const crc32 = (bytes) => {
  let c = 0xffffffff;
  for (const byte of bytes) c = sums[(c ^ byte) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
};

/** Where a ZIP's entries keep their data, by its directory; null for what isn't one this reads. */
export function entriesOf(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let end = bytes.length - 22;
  for (const least = Math.max(0, end - 0xffff); end >= least && view.getUint32(end, true) !== 0x06054b50;) end -= 1;
  if (end < 0 || view.getUint32(end, true) !== 0x06054b50) return null;
  const count = view.getUint16(end + 10, true);
  let at = view.getUint32(end + 16, true);
  const entries = [];
  const letters = new TextDecoder();
  for (let n = 0; n < count; n += 1) {
    if (at + 46 > bytes.length || view.getUint32(at, true) !== 0x02014b50) return null;
    const nameLength = view.getUint16(at + 28, true);
    const length = view.getUint32(at + 20, true);
    const header = view.getUint32(at + 42, true);
    if (header + 30 > bytes.length || view.getUint32(header, true) !== 0x04034b50) return null;
    const data = header + 30 + view.getUint16(header + 26, true) + view.getUint16(header + 28, true);
    if (data + length > bytes.length) return null;
    entries.push({
      name: letters.decode(bytes.subarray(at + 46, at + 46 + nameLength)), at: data, length,
      packed: view.getUint16(at + 10, true) !== 0, crc: view.getUint32(at + 16, true), size: view.getUint32(at + 24, true),
    });
    at += 46 + nameLength + view.getUint16(at + 30, true) + view.getUint16(at + 32, true);
  }
  return entries;
}

/** A part's bytes as the file means them. */
export async function partOf(bytes, { at, length, packed }) {
  const held = bytes.subarray(at, at + length);
  if (!packed) return held;
  return new Uint8Array(await new Response(new Blob([held]).stream().pipeThrough(new DecompressionStream("deflate-raw"))).arrayBuffer());
}

const packed = async (bytes) =>
  new Uint8Array(await new Response(new Blob([bytes]).stream().pipeThrough(new CompressionStream("deflate-raw"))).arrayBuffer());

const fields = (size, values) => {
  const view = new DataView(new ArrayBuffer(size));
  for (const [offset, value, width] of values) (width === 4 ? view.setUint32(offset, value >>> 0, true) : view.setUint16(offset, value, true));
  return new Uint8Array(view.buffer);
};

/** A part as a ZIP keeps it, packed or not, with the sum and the length of what it is unpacked. */
const keptOf = async (name, bytes, stored) =>
  ({ name, bytes: stored ? bytes : await packed(bytes), packed: !stored, crc: crc32(bytes), size: bytes.length });

/** A ZIP of the files in their order; those marked stored aren't packed. Names are UTF-8 (bit 11). */
export const zipOf = async (files) =>
  zipOfKept(await Promise.all(files.map((file) => keptOf(...file))));

/**
 * A ZIP of these entries with the parts `made` names holding those bytes instead, and without the parts it names null:
 * every other part is kept packed as it was. `atOnce`, those bytes aren't packed, which the browser takes a while over.
 */
export async function withParts(bytes, entries, made, atOnce = false) {
  const parts = entries.filter(({ name }) => made.get(name) !== null).map(({ name, at, length, packed, crc, size }) => {
    const anew = made.get(name);
    return anew ? keptOf(name, anew, atOnce || !packed) : { name, bytes: bytes.subarray(at, at + length), packed, crc, size };
  });
  return zipOfKept(await Promise.all(parts));
}

function zipOfKept(files) {
  const parts = [];
  const central = [];
  let at = 0;
  for (const { name, bytes, packed, crc, size } of files) {
    const title = new TextEncoder().encode(name);
    const method = packed ? 8 : 0;
    parts.push(fields(30, [[0, 0x04034b50, 4], [4, 20, 2], [6, 0x0800, 2], [8, method, 2], [14, crc, 4], [18, bytes.length, 4], [22, size, 4], [26, title.length, 2]]), title, bytes);
    central.push(fields(46, [[0, 0x02014b50, 4], [4, 20, 2], [6, 20, 2], [8, 0x0800, 2], [10, method, 2], [16, crc, 4], [20, bytes.length, 4], [24, size, 4],
      [28, title.length, 2], [42, at, 4]]), title);
    at += 30 + title.length + bytes.length;
  }
  const size = central.reduce((sum, part) => sum + part.length, 0);
  const all = [...parts, ...central, fields(22, [[0, 0x06054b50, 4], [8, files.length, 2], [10, files.length, 2], [12, size, 4], [16, at, 4]])];
  const out = new Uint8Array(all.reduce((sum, part) => sum + part.length, 0));
  all.reduce((offset, part) => (out.set(part, offset), offset + part.length), 0);
  return out;
}
