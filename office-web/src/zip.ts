// An Office or HWPX file is a ZIP: where its parts' bytes are, and a part
// read from them.

export type Entry = {
  name: string;
  /** Where its bytes are in the ZIP, how many, and whether they are packed (deflate). */
  at: number;
  length: number;
  packed: boolean;
  crc: number;
};

/** Where a ZIP's entries keep their data, by its directory; null for what isn't one this reads. */
export function entriesOf(bytes: Uint8Array): Entry[] | null {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let end = bytes.length - 22;
  for (const least = Math.max(0, end - 0xffff); end >= least && view.getUint32(end, true) !== 0x06054b50; ) end--;
  if (end < 0 || view.getUint32(end, true) !== 0x06054b50) return null;
  const count = view.getUint16(end + 10, true);
  let at = view.getUint32(end + 16, true);
  const entries: Entry[] = [];
  const letters = new TextDecoder();
  for (let n = 0; n < count; n++) {
    if (at + 46 > bytes.length || view.getUint32(at, true) !== 0x02014b50) return null;
    const nameLength = view.getUint16(at + 28, true);
    const length = view.getUint32(at + 20, true);
    const header = view.getUint32(at + 42, true);
    if (header + 30 > bytes.length || view.getUint32(header, true) !== 0x04034b50) return null;
    const data = header + 30 + view.getUint16(header + 26, true) + view.getUint16(header + 28, true);
    if (data + length > bytes.length) return null;
    entries.push({ name: letters.decode(bytes.subarray(at + 46, at + 46 + nameLength)), at: data, length, packed: view.getUint16(at + 10, true) !== 0, crc: view.getUint32(at + 16, true) });
    at += 46 + nameLength + view.getUint16(at + 30, true) + view.getUint16(at + 32, true);
  }
  return entries;
}

/** A part's bytes as the file means them. */
export async function partOf(bytes: Uint8Array, { at, length, packed }: Entry): Promise<Uint8Array> {
  const held = bytes.subarray(at, at + length);
  if (!packed) return held;
  return new Uint8Array(await new Response(new Blob([held as BlobPart]).stream().pipeThrough(new DecompressionStream("deflate-raw"))).arrayBuffer());
}

/**
 * A part's bytes as the file means them, a piece at a time, till `enough` has had what it wants of them: the rest
 * is never unpacked, nor any of it kept, so that what is read at the head or looked for across a large part takes
 * no more than a piece at once.
 */
export async function partPieces(bytes: Uint8Array, { at, length, packed }: Entry, enough: (piece: Uint8Array) => boolean): Promise<void> {
  const held = bytes.subarray(at, at + length);
  if (!packed) return void enough(held);
  const pieces = new Blob([held as BlobPart]).stream().pipeThrough(new DecompressionStream("deflate-raw")).getReader();
  try {
    for (let read = await pieces.read(); !read.done; read = await pieces.read()) if (enough(read.value)) return;
  } finally {
    await pieces.cancel().catch(() => undefined);
  }
}
