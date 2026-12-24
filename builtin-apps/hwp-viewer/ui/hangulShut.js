// What a Hangul file says of itself before any of it is read by its engine:
// whether it is kept shut, and by what — the office's editor and the screen a
// page's file opens in both ask for a password in place of its pages, and
// this is how each knows to —, and what whoever made it holds back of it.

const letters = new TextEncoder();
const signature = letters.encode("HWP Document File");
const startsAt = (bytes, at) => signature.every((letter, n) => bytes[at + n] === letter);

/**
 * What a file says keeps it shut: "password", an HWP by its header's mark, an HWPX by its list of parts; "distribution",
 * an HWPX its maker saved for distribution, shut the same way with no password to ask for: by a key its maker's program
 * alone knows (an HWP saved so opens for anyone, hangulHeld); "" for one that is open.
 */
export async function hangulShut(bytes) {
  if (bytes[0] === 0x50 && bytes[1] === 0x4b) {
    if (!(await partOf(bytes, "META-INF/manifest.xml")).includes("encryption-data")) return "";
    const opened = /<[\w:.-]+(?:\s[^>]*)?>/u.exec(await partOf(bytes, "Contents/content.hpf"));
    return opened && /[\s:]distribution\s*=\s*["']1["']/u.test(opened[0]) ? "distribution" : "password";
  }
  // The oldest (3.0): whether it is shut is 96 bytes into what follows its 30 of signature.
  if (startsAt(bytes, 0)) return bytes[126] || bytes[127] ? "password" : "";
  return marksOf(bytes) & 2 ? "password" : "";
}

/** The marks of an HWP 5 file, a compound file, whose header's stream starts on one of its 64 bytes, with them 36 in; 0 for any other. */
function marksOf(bytes) {
  for (let at = 512; at + 40 <= bytes.length; at += 64) if (bytes[at] === signature[0] && startsAt(bytes, at)) return bytes[at + 36];
  return 0;
}

/** The words of a part of a ZIP, as an HWPX lists its parts in one and says in another what it is; none where the ZIP has no such part or can't be read. */
async function partOf(bytes, called) {
  const none = "";
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let end = bytes.length - 22;
  for (const least = Math.max(0, end - 0xffff); end >= least && view.getUint32(end, true) !== 0x06054b50;) end -= 1;
  if (end < 0 || view.getUint32(end, true) !== 0x06054b50) return none;
  const name = letters.encode(called);
  for (let at = view.getUint32(end + 16, true), left = view.getUint16(end + 10, true); left > 0 && at + 46 <= bytes.length; left -= 1) {
    if (view.getUint32(at, true) !== 0x02014b50) return none;
    const nameLength = view.getUint16(at + 28, true);
    if (nameLength === name.length && name.every((letter, n) => bytes[at + 46 + n] === letter)) {
      const header = view.getUint32(at + 42, true);
      if (header + 30 > bytes.length) return none;
      const from = header + 30 + view.getUint16(header + 26, true) + view.getUint16(header + 28, true);
      const part = bytes.subarray(from, from + view.getUint32(at + 20, true));
      if (view.getUint16(at + 10, true) === 0) return new TextDecoder().decode(part);
      const unpacked = new Blob([part]).stream().pipeThrough(new DecompressionStream("deflate-raw"));
      return new Response(unpacked).text().catch(() => none);
    }
    at += 46 + nameLength + view.getUint16(at + 30, true) + view.getUint16(at + 32, true);
  }
  return none;
}

/**
 * What whoever made a file holds back of it from everyone who has it: null for nothing. A Hangul file saved for
 * distribution ("배포용 문서") isn't to be changed, nor copied or printed from where they chose so. The server says the
 * same of a file it keeps (internal/filetext/hwp_distributed.go), by Hancom's published description of these files; a
 * screen asks the file's bytes, as it has those of an earlier version, of a page's file, or of one kept here with no
 * server to ask. One that doesn't say what it holds back is taken to hold it all.
 */
export function hangulHeld(bytes) {
  if (!(marksOf(bytes) & 4)) return null;
  try {
    const chosen = chosenIn(new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength));
    return { copying: Boolean(chosen & 1), printing: Boolean(chosen & 2) };
  } catch {
    return { copying: true, printing: true };
  }
}

/** The record a distributed section starts with: its tag and its length, then 256 bytes that hide the choices. */
const RECORD = 28 | 256 << 20;
const RECORD_LENGTH = 4 + 256;

/** The choices of a distributed file, by the first section of its ViewText; past the end of it, or nowhere in it, it throws. */
function chosenIn(view) {
  const word = (at) => view.getUint32(at, true);
  const sector = 1 << view.getUint16(0x1e, true);
  const place = (number) => (number + 1) * sector;
  const each = sector / 4;
  /** The sector a sector goes on in, by the file's table of them: the table's own are named in the file's head, then in a chain. */
  const after = (number) => {
    let at = Math.floor(number / each);
    if (at < 109) return word(place(word(0x4c + at * 4)) + (number % each) * 4);
    let more = word(0x44);
    for (at -= 109; at >= each - 1; at -= each - 1) more = word(place(more) + sector - 4);
    return word(place(word(place(more) + at * 4)) + (number % each) * 4);
  };
  /** Where a place of what starts in a sector is in the file. */
  const along = (first, offset) => {
    let number = first;
    for (let left = Math.floor(offset / sector); left > 0; left -= 1) number = after(number);
    return place(number) + (offset % sector);
  };
  let names = word(0x30);
  const root = place(names);
  /** The record a stream starts with: a small stream is kept in the root's own, 64 bytes at a time, by a table of its own. */
  const recordOf = (entry) => {
    const record = new Uint8Array(RECORD_LENGTH);
    const large = word(entry + 0x78) >= word(0x38);
    let part = word(entry + 0x74);
    for (let at = 0; at < RECORD_LENGTH; at += 64) {
      const from = large ? place(part) + at : along(word(root + 0x74), part * 64);
      for (let more = 0; more < 64 && at + more < RECORD_LENGTH; more += 1) record[at + more] = view.getUint8(from + more);
      if (!large && at + 64 < RECORD_LENGTH) part = word(along(word(0x3c), part * 4));
    }
    return new DataView(record.buffer);
  };
  // The streams' names, a sector of them after another. Two are named Section0: BodyText's says to an older reader
  // what the file is, and ViewText's alone starts with the record.
  for (let left = view.byteLength / sector; left > 0; left -= 1, names = after(names)) {
    for (let entry = place(names); entry < place(names) + sector; entry += 128) {
      if (word(entry + 0x78) < RECORD_LENGTH || ![..."Section0"].every((letter, at) => view.getUint16(entry + at * 2, true) === letter.charCodeAt(0))) continue;
      const record = recordOf(entry);
      if (record.getUint32(0, true) !== RECORD) continue;
      // What the record hides is masked by runs of one byte, each run's byte and its length the next two of the
      // sequence its first four seed; the choices stand after the hash the rest is encrypted by.
      const seed = record.getUint32(4, true);
      const wanted = 4 + (seed & 0xf) + 80;
      let state = seed;
      const next = () => ((state = (Math.imul(state, 214013) + 2531011) >>> 0) >>> 16) & 0x7fff;
      for (let at = 0; ;) {
        const mask = next() & 0xff;
        at += (next() & 0xf) + 1;
        if (at > wanted) return record.getUint8(4 + wanted) ^ mask;
      }
    }
  }
  throw new Error("no choices in the file");
}
