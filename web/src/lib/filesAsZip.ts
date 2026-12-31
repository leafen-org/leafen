import { composedWords } from "./composedPastes";
import { FileImportTooLargeError } from "./importOutputBudget";
import { getCrcTable } from "./nativeArchiveZip";

// Files the person has loose — a folder dropped, notes chosen together — as
// the one ZIP the import and the import toolbox's tools take, made here. None
// is packed: a file's bytes stay where the browser keeps them, read once for
// their sum a piece at a time, so a long video never stands in memory whole.

/** A count or a place this large, or larger, stands in the ZIP's larger form (ZIP64), and these in its own fields. */
const WIDE = 0xffffffff;
const WIDE_COUNT = 0xffff;
/** A folder's history of changes, which no one means by its files. */
const LEFT_OUT = new Set([".git"]);

/** A file by its path in the ZIP; a folder with nothing in it by its path and "/", with no file. */
export type ZippedFile = { path: string; file: Blob | null };

/** The numbers one after another, each with how many bytes it takes. */
function fields(...values: readonly (readonly [value: number, bytes: 2 | 4 | 8])[]) {
  const view = new DataView(new ArrayBuffer(values.reduce((sum, [, bytes]) => sum + bytes, 0)));
  let at = 0;
  for (const [value, bytes] of values) {
    if (bytes === 8) view.setBigUint64(at, BigInt(value), true);
    else if (bytes === 4) view.setUint32(at, value, true);
    else view.setUint16(at, value, true);
    at += bytes;
  }
  return view.buffer;
}

/** The file's CRC-32, as its entry carries it. */
async function sumOf(file: Blob) {
  const table = getCrcTable(), reader = file.stream().getReader();
  let crc = 0xffffffff;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return (crc ^ 0xffffffff) >>> 0;
    for (const byte of value) crc = (crc >>> 8) ^ table[(crc ^ byte) & 0xff]!;
  }
}

/** A ZIP of the files in their order, named `name`; FileImportTooLargeError for more than `most` bytes of them. */
export async function filesAsZip(name: string, files: readonly ZippedFile[], most = Infinity): Promise<File> {
  if (files.reduce((sum, { file }) => sum + (file?.size ?? 0), 0) > most) throw new FileImportTooLargeError("The files are too large for a ZIP.");
  const parts: BlobPart[] = [];
  const central: BlobPart[] = [];
  let at = 0, centralBytes = 0;
  for (const { path, file } of files) {
    const title = new TextEncoder().encode(composedWords(path));
    const size = file?.size ?? 0, sum = file ? await sumOf(file) : 0;
    // The reader's version, 45 for the larger form; bit 11, that the name is
    // UTF-8; the bytes as they were (method 0); and no time.
    const wide = size >= WIDE || at >= WIDE;
    const kept = wide ? WIDE : size, version = wide ? 45 : 20;
    const same = [[version, 2], [0x0800, 2], [0, 2], [0, 4], [sum, 4], [kept, 4], [kept, 4], [title.length, 2]] as const;
    const head = fields([0x04034b50, 4], ...same, [wide ? 20 : 0, 2]);
    const sizes = wide ? fields([1, 2], [16, 2], [size, 8], [size, 8]) : new ArrayBuffer(0);
    parts.push(head, title, sizes);
    if (file) parts.push(file);
    const entry = fields([0x02014b50, 4], [version, 2], ...same, [wide ? 28 : 0, 2], [0, 2], [0, 2], [0, 2], [0, 4], [wide ? WIDE : at, 4]);
    const places = wide ? fields([1, 2], [24, 2], [size, 8], [size, 8], [at, 8]) : new ArrayBuffer(0);
    central.push(entry, title, places);
    centralBytes += entry.byteLength + title.length + places.byteLength;
    at += head.byteLength + title.length + sizes.byteLength + size;
  }
  const count = files.length;
  if (count >= WIDE_COUNT || at >= WIDE) {
    central.push(fields([0x06064b50, 4], [44, 8], [45, 2], [45, 2], [0, 4], [0, 4], [count, 8], [count, 8], [centralBytes, 8], [at, 8]),
      fields([0x07064b50, 4], [0, 4], [at + centralBytes, 8], [1, 4]));
  }
  const shown = Math.min(count, WIDE_COUNT);
  const end = fields([0x06054b50, 4], [0, 2], [0, 2], [shown, 2], [shown, 2], [centralBytes, 4], [Math.min(at, WIDE), 4], [0, 2]);
  return new File([...parts, ...central, end], `${composedWords(name)}.zip`, { type: "application/zip" });
}

/** A folder dropped from the computer as its ZIP, as if the person had compressed it; as filesAsZip for more than `most`. */
export async function folderAsZip(folder: FileSystemDirectoryEntry, most: number): Promise<File> {
  const files: ZippedFile[] = [];
  const walk = async (entry: FileSystemEntry, above: string): Promise<void> => {
    const path = `${above}${entry.name}`;
    if (entry.isFile) {
      files.push({ path, file: await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject)) });
      return;
    }
    const reader = (entry as FileSystemDirectoryEntry).createReader();
    const inside: FileSystemEntry[] = [];
    // A folder is read a hundred or so at a time, until nothing more comes.
    for (;;) {
      const more = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject));
      if (!more.length) break;
      inside.push(...more);
    }
    if (!inside.length) files.push({ path: `${path}/`, file: null });
    for (const next of inside) if (!LEFT_OUT.has(next.name)) await walk(next, `${path}/`);
  };
  await walk(folder, "");
  return filesAsZip(folder.name, files, most);
}
