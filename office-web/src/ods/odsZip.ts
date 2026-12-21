// An OpenDocument file's ZIP: its type first and stored as it is, as the
// format asks, the other parts packed (deflate) by the browser.
import { crc32 } from "../menus/bookFiles";

const packed = async (bytes: Uint8Array): Promise<Uint8Array> =>
  new Uint8Array(await new Response(new Blob([bytes as BlobPart]).stream().pipeThrough(new CompressionStream("deflate-raw"))).arrayBuffer());

const fields = (size: number, values: [offset: number, value: number, width: 2 | 4][]): Uint8Array => {
  const view = new DataView(new ArrayBuffer(size));
  for (const [offset, value, width] of values) (width === 4 ? view.setUint32(offset, value >>> 0, true) : view.setUint16(offset, value, true));
  return new Uint8Array(view.buffer);
};

/** A ZIP of the files in their order; those marked stored aren't packed. Names are UTF-8 (bit 11). */
export async function zipOf(files: [name: string, bytes: Uint8Array, stored: boolean][]): Promise<Uint8Array> {
  const parts: Uint8Array[] = [];
  const central: Uint8Array[] = [];
  let at = 0;
  for (const [name, bytes, stored] of files) {
    const title = new TextEncoder().encode(name);
    const kept = stored ? bytes : await packed(bytes);
    const sum = crc32(bytes);
    const method = stored ? 0 : 8;
    parts.push(fields(30, [[0, 0x04034b50, 4], [4, 20, 2], [6, 0x0800, 2], [8, method, 2], [14, sum, 4], [18, kept.length, 4], [22, bytes.length, 4], [26, title.length, 2]]), title, kept);
    central.push(fields(46, [[0, 0x02014b50, 4], [4, 20, 2], [6, 20, 2], [8, 0x0800, 2], [10, method, 2], [16, sum, 4], [20, kept.length, 4], [24, bytes.length, 4],
      [28, title.length, 2], [42, at, 4]]), title);
    at += 30 + title.length + kept.length;
  }
  const size = central.reduce((sum, part) => sum + part.length, 0);
  const all = [...parts, ...central, fields(22, [[0, 0x06054b50, 4], [8, files.length, 2], [10, files.length, 2], [12, size, 4], [16, at, 4]])];
  const out = new Uint8Array(all.reduce((sum, part) => sum + part.length, 0));
  all.reduce((offset, part) => (out.set(part, offset), offset + part.length), 0);
  return out;
}
