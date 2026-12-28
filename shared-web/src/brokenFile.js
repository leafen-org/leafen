// Whether a file kept as a package of parts — a Word, Excel or PowerPoint one, a Hangul one — is whole: each of its
// parts unpacks, and what says something in it reads to its end. An engine given one that isn't may open it and say
// nothing: it reads as far as the break and takes the rest for not being there, so the file shows with less in it, or
// blank, and a save writes it back so. Whoever opens a file to be changed asks here first, and has one that is broken
// read and not saved over; whoever only shows it says that some of it is missing.

const letters = new TextDecoder(), narrow = new TextDecoder("latin1");
const LT = 60, GT = 62, AMP = 38, SLASH = 47, QUOTE = 34, APOSTROPHE = 39, QUESTION = 63, BANG = 33, SEMICOLON = 59;
const isSpace = (byte) => byte === 32 || byte === 10 || byte === 13 || byte === 9;
/** How long an entity's name may be: what XML names itself, and a letter by its number. */
const LONGEST_ENTITY = 10;
const ENTITY = /^(?:lt|gt|amp|quot|apos|#\d{1,7}|#x[0-9a-fA-F]{1,6})$/u;

/**
 * Reads XML as it comes, piece by piece, for whether it holds together: every tag opened is closed in its turn, a tag
 * and what is quoted in it end, an & begins the name of a letter. `take` reads the next piece and answers false once
 * it doesn't; `whole` says, after the last, whether it came to its end. What follows the end of it isn't looked at.
 */
export function xmlReader() {
  // Where in it the next byte is: between tags ("words"), in a tag, or in what isn't read ("until" its end comes).
  let at = "words", quote = 0, until = "", seen = "", closing = false, slash = false, named = false, name = 0, length = 0, entity = "";
  let begun = false, over = false, broken = false;
  // The tags open, by a number made of each one's name.
  const open = [];
  const tagEnds = () => {
    const tag = name * 4096 + (length & 4095);
    at = "words";
    if (closing) {
      if (open.pop() !== tag) return false;
      over = !open.length;
    } else if (!slash) open.push(tag);
    else over = !open.length;
    begun = true;
    return true;
  };
  const next = (byte) => {
    if (at === "words") {
      if (byte === LT) (at = "tag", closing = slash = named = false, name = length = 0);
      else if (byte === AMP) (at = "entity", entity = "");
      return true;
    }
    if (at === "tag") {
      if (!length && !closing) {
        if (byte === SLASH) return (closing = true);
        if (byte === QUESTION) return (at = "until", until = "?>", seen = "", true);
        if (byte === BANG) return (at = "bang", seen = "", true);
      }
      if (byte === GT) return length > 0 && tagEnds();
      if (byte === LT) return false;
      slash = byte === SLASH;
      if (isSpace(byte) || slash) return length > 0 && (named = true);
      if (!named) {
        name = (Math.imul(name, 31) + byte) >>> 0;
        length += 1;
        return true;
      }
      if (byte === QUOTE || byte === APOSTROPHE) (at = "quoted", quote = byte);
      return true;
    }
    if (at === "quoted") {
      if (byte === quote) at = "tag";
      else if (byte === AMP) (at = "quotedEntity", entity = "");
      return byte !== LT;
    }
    if (at === "entity" || at === "quotedEntity") {
      if (byte !== SEMICOLON) return (entity += String.fromCharCode(byte)).length <= LONGEST_ENTITY;
      at = at === "entity" ? "words" : "quoted";
      return ENTITY.test(entity);
    }
    seen += String.fromCharCode(byte);
    if (at === "until") {
      if (seen.endsWith(until)) at = "words";
      else if (seen.length > 8) seen = seen.slice(-3);
      return true;
    }
    // After "<!": a comment, words as they are, or what the file says of its kind.
    if (seen === "--") (at = "until", until = "-->", seen = "");
    else if (seen === "[CDATA[") (at = "until", until = "]]>", seen = "");
    else if (seen.startsWith("DOCTYPE") && byte === GT) at = "words";
    return true;
  };
  return {
    take(piece) {
      for (let n = 0; n < piece.length && !over && !broken; n += 1) {
        // Words between tags, most of a file, are passed over to the next tag or letter named.
        if (at === "words") while (n < piece.length && piece[n] !== LT && piece[n] !== AMP) n += 1;
        if (n < piece.length && !next(piece[n])) broken = true;
      }
      return !broken;
    },
    whole: () => begun && over && !broken,
  };
}

/** How long the reading of a large file holds the page at a time, in milliseconds, and how much of what isn't packed is about as long. */
const TURN_MS = 10;
const PIECE = 1 << 21;
/** Lets what else waits on the page go first; a page not looked at isn't held back, as it would be by a timer. */
const turn = () => new Promise((done) => {
  const { port1, port2 } = new MessageChannel();
  port1.onmessage = () => (port1.close(), done());
  port2.postMessage(0);
});

const crcOf = new Uint32Array(256).map((_, n) => {
  let sum = n;
  for (let bit = 0; bit < 8; bit += 1) sum = sum & 1 ? (sum >>> 1) ^ 0xedb88320 : sum >>> 1;
  return sum;
});

/** Unpacks what is packed (deflate), a piece at a time, `each` told each: whether it came to its end as it should. */
async function unpacked(packed, each) {
  const pieces = new Blob([packed]).stream().pipeThrough(new DecompressionStream("deflate-raw")).getReader();
  let since = performance.now();
  try {
    for (let read = await pieces.read(); !read.done; read = await pieces.read()) {
      if (each(read.value) === false) return void (await pieces.cancel().catch(() => undefined)), false;
      if (performance.now() - since > TURN_MS) (await turn(), since = performance.now());
    }
    return true;
  } catch {
    return false;
  }
}

/** What a file is made in a way that isn't read here: nothing is said of it. */
class Untold extends Error {}

/** The parts of a ZIP by its directory; null where it has none, or one that points past the file. */
function partsOf(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let end = bytes.length - 22;
  for (const least = Math.max(0, end - 0xffff); end >= least && view.getUint32(end, true) !== 0x06054b50;) end -= 1;
  if (end < 0 || view.getUint32(end, true) !== 0x06054b50) return null;
  const parts = [], elsewhere = 0xffffffff;
  for (let at = view.getUint32(end + 16, true), left = view.getUint16(end + 10, true); left > 0; left -= 1) {
    // One written for more than four gigabytes says its places in fields of their own.
    if (at === elsewhere || left === 0xffff) throw new Untold();
    if (at + 46 > bytes.length || view.getUint32(at, true) !== 0x02014b50) return null;
    const nameLength = view.getUint16(at + 28, true), size = view.getUint32(at + 20, true), header = view.getUint32(at + 42, true);
    if (size === elsewhere || header === elsewhere) throw new Untold();
    if (header + 30 > bytes.length) return null;
    const from = header + 30 + view.getUint16(header + 26, true) + view.getUint16(header + 28, true);
    if (from + size > bytes.length) return null;
    parts.push({
      name: letters.decode(bytes.subarray(at + 46, at + 46 + nameLength)), held: bytes.subarray(from, from + size),
      packed: view.getUint16(at + 10, true) !== 0, crc: view.getUint32(at + 16, true),
    });
    at += 46 + nameLength + view.getUint16(at + 30, true) + view.getUint16(at + 32, true);
  }
  return parts;
}

/** Whether a part of a ZIP is as it was put there: it unpacks to what it was made of. `each` is told its bytes, a piece at a time, and answers false for no more. */
async function asPut({ held, packed, crc }, each = () => true) {
  let sum = 0xffffffff;
  const heard = (piece) => {
    for (let n = 0; n < piece.length; n += 1) sum = crcOf[(sum ^ piece[n]) & 0xff] ^ (sum >>> 8);
    return each(piece);
  };
  if (packed) return (await unpacked(held, heard)) && (sum ^ 0xffffffff) >>> 0 === crc;
  for (let from = 0; from < held.length; from += PIECE) {
    if (from) await turn();
    if (heard(held.subarray(from, from + PIECE)) === false) return false;
  }
  return (sum ^ 0xffffffff) >>> 0 === crc;
}

/** The same of one that is XML, which holds together too; `also` is told its bytes. */
async function xmlWhole(part, also = () => undefined) {
  const reader = xmlReader();
  let wide = null, first = true;
  return (await asPut(part, (piece) => {
    also(piece);
    // Words of two bytes each, which XML may be in: read as their letters.
    if (first && piece.length > 1) (wide = piece[0] === 0xff && piece[1] === 0xfe ? new TextDecoder("utf-16le") : piece[0] === 0xfe && piece[1] === 0xff ? new TextDecoder("utf-16be") : null, first = false);
    return reader.take(wide ? new TextEncoder().encode(wide.decode(piece, { stream: true })) : piece);
  })) && reader.whole();
}

/** The streams of a compound file, as a Hangul one (HWP 5) is, by their folder and name; null where it can't be read as one. */
function streamsOf(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const word = (at) => view.getUint32(at, true), LAST = 0xfffffffa;
  const sector = 1 << view.getUint16(0x1e, true), each = sector / 4;
  const place = (number) => (number + 1) * sector;
  const tables = [];
  for (let n = 0; n < 109; n += 1) if (word(0x4c + n * 4) < LAST) tables.push(word(0x4c + n * 4));
  for (let more = word(0x44), left = word(0x48); more < LAST && left > 0; left -= 1, more = word(place(more) + sector - 4)) {
    for (let n = 0; n < each - 1; n += 1) if (word(place(more) + n * 4) < LAST) tables.push(word(place(more) + n * 4));
  }
  /** What is in the sectors from the first on, each where the one before it says. */
  const along = (first, size, after, from, unit) => {
    const all = new Uint8Array(size);
    let number = first;
    for (let at = 0; at < size; at += unit, number = after(number)) {
      const piece = from(number);
      if (piece.length < Math.min(unit, size - at)) throw new Error("cut short");
      all.set(piece.subarray(0, Math.min(unit, size - at)), at);
    }
    return all;
  };
  const after = (number) => word(place(tables[Math.floor(number / each)]) + (number % each) * 4);
  const large = (first, size) => along(first, size, after, (number) => bytes.subarray(place(number), place(number) + sector), sector);
  const lengthOf = (first) => {
    let count = 0;
    for (let number = first; number < LAST; number = after(number)) if ((count += 1) * sector > bytes.length) throw new Error("in a ring");
    return count * sector;
  };
  const names = large(word(0x30), lengthOf(word(0x30)));
  const entries = new DataView(names.buffer);
  const entry = (n) => {
    const at = n * 128, long = Math.max(0, entries.getUint16(at + 64, true) - 2);
    return {
      name: new TextDecoder("utf-16le").decode(names.subarray(at, at + Math.min(64, long))), kind: names[at + 66],
      before: entries.getUint32(at + 68, true), next: entries.getUint32(at + 72, true), child: entries.getUint32(at + 76, true),
      first: entries.getUint32(at + 116, true), size: entries.getUint32(at + 120, true),
    };
  };
  const root = entry(0), small = 64;
  let within = null, table = null;
  const smallOnes = (first, size) => {
    within ??= large(root.first, root.size);
    table ??= new DataView(large(word(0x3c), lengthOf(word(0x3c))).buffer);
    return along(first, size, (number) => table.getUint32(number * 4, true), (number) => within.subarray(number * small, number * small + small), small);
  };
  const streams = new Map();
  const walk = (n, folder, seen) => {
    if (n >= names.length / 128 || seen.has(n)) return;
    seen.add(n);
    const one = entry(n);
    walk(one.before, folder, seen);
    if (one.kind === 1) walk(one.child, `${folder}${one.name}/`, seen);
    else if (one.kind === 2) streams.set(`${folder}${one.name}`, () => (one.size < word(0x38) ? smallOnes : large)(one.first, one.size));
    walk(one.next, folder, seen);
  };
  walk(root.child, "", new Set());
  return streams;
}

/**
 * Whether a stream of a Hangul file's records comes to its end with the last of them, each as long as it says. Hancom's
 * programs leave eight bytes after what is packed, which nothing unpacks; what can't be unpacked at all its engine says itself.
 */
async function recordsWhole(held, packed) {
  if (!packed) {
    const reader = recordReader();
    reader.take(held);
    return reader.whole();
  }
  for (const length of [held.length, held.length - 8]) {
    const reader = recordReader();
    if (length > 0 && (await unpacked(held.subarray(0, length), reader.take))) return reader.whole();
  }
  return true;
}

/** Goes from record to record as they come, by the length in the head of each. */
function recordReader() {
  // How much has come, where the next record starts, and a head cut by a piece's end.
  let come = 0, next = 0, head = [];
  return {
    take(piece) {
      for (let at = next + head.length - come; at < piece.length; at = next + head.length - come) {
        head.push(piece[at]);
        const size = head.length < 4 ? null : (head[2] >> 4) | (head[3] << 4);
        // The longest says its length in four bytes more.
        if (size === null || (size === 0xfff && head.length < 8)) continue;
        next += head.length + (size === 0xfff ? (head[4] | (head[5] << 8) | (head[6] << 16) | (head[7] << 24)) >>> 0 : size);
        head = [];
      }
      come += piece.length;
    },
    whole: () => come > 0 && next === come && !head.length,
  };
}

async function hangulBroken(bytes) {
  const broken = [];
  try {
    const streams = streamsOf(bytes), marks = streams.get("FileHeader")()[36];
    // What a password, or its maker, keeps shut can't be looked into; its engine opens it or doesn't.
    if (marks & 6) return [];
    for (const [name, held] of streams) {
      if (/^(?:DocInfo|BodyText\/Section\d+)$/u.test(name) && !(await recordsWhole(held(), Boolean(marks & 1)))) broken.push(name);
    }
  } catch {
    // Not a Hangul file, or one its engine can't make out either.
  }
  return broken;
}

const RELS = /(?:^|\/)_rels\/[^/]*\.rels$/iu;

/** The parts an Office file's part says it is made with (`xl/_rels/workbook.xml.rels` for `xl/workbook.xml`), by their names. */
function madeWith(rels, words) {
  const folder = rels.slice(0, rels.lastIndexOf("_rels/"));
  const named = [];
  for (const [one] of words.matchAll(/<(?:[\w.-]+:)?Relationship\s[^>]*>/gu)) {
    const target = /\sTarget\s*=\s*(?:"([^"]*)"|'([^']*)')/u.exec(one);
    const at = (target?.[1] ?? target?.[2] ?? "").replace(/&amp;/gu, "&");
    if (!at || at.startsWith("#") || /\sTargetMode\s*=\s*["']External["']/iu.test(one)) continue;
    // Read as an address: from the folder of what names it, or from the top of the file.
    named.push(new URL(at, `file:///${folder}`).pathname.slice(1));
  }
  return named;
}
/** A part's name as names are told apart: whatever its letters' size, or how an address writes them. */
const known = (name) => {
  try {
    return decodeURIComponent(name).toLowerCase();
  } catch {
    return name.toLowerCase();
  }
};

/** The words of a part, whole. */
async function wordsOf({ held, packed }) {
  const pieces = [];
  if (!packed) pieces.push(held);
  else await unpacked(held, (piece) => void pieces.push(piece));
  return letters.decode(await new Blob(pieces).arrayBuffer());
}

/**
 * What of a file can't be read, by its parts' names: none for one that is whole, for one that is no package of parts,
 * and for one a password keeps shut, which its engine opens or doesn't. One cut short, whose parts can't be told, is
 * broken as "the file".
 */
export async function brokenIn(bytes) {
  if (bytes[0] === 0xd0 && bytes[1] === 0xcf && bytes[2] === 0x11 && bytes[3] === 0xe0) return hangulBroken(bytes);
  if (bytes[0] !== 0x50 || bytes[1] !== 0x4b) return [];
  let parts;
  try {
    parts = partsOf(bytes);
  } catch {
    return [];
  }
  if (!parts) return ["the file"];
  const there = new Map(parts.map((part) => [known(part.name), part]));
  return [...there.keys()].some((name) => /^contents\/[^/]+\.(?:xml|hpf)$/u.test(name)) ? hangulPartsBroken(parts, there) : officePartsBroken(parts, there);
}

/**
 * A Word, Excel or PowerPoint file's, of the parts its others say they are made with, what is missing of them too: one
 * nothing names is nothing of it, nor is a picture that isn't there, which some programs name all the same. What other
 * programs keep in it for themselves (customXml) isn't read by its engine either, which writes it back as it was.
 */
async function officePartsBroken(parts, there) {
  const broken = [], wanted = new Set();
  for (const part of parts) {
    if (!RELS.test(part.name)) continue;
    if (!(await xmlWhole(part))) broken.push(part.name);
    else for (const name of madeWith(part.name, await wordsOf(part))) wanted.add(known(name));
  }
  for (const name of wanted) {
    const part = there.get(name), isXml = name.endsWith(".xml"), about = name.startsWith("docprops/");
    if (name.startsWith("customxml/") || (!part && (!isXml || about)) || (about && !isXml)) continue;
    if (!isXml) {
      if (!(await asPut(part))) broken.push(part.name);
      continue;
    }
    // What it is made with is said in a part beside it, which it points into: gone, none of that is found.
    const beside = name.replace(/([^/]*)$/u, "_rels/$1.rels");
    let points = false, last = "";
    const pointing = (piece) => {
      const words = last + narrow.decode(piece);
      points ||= /\sr:(?:id|embed|link)="[^"]/u.test(words);
      last = words.slice(-12);
    };
    if (!part || !(await xmlWhole(part, there.has(beside) ? undefined : pointing))) broken.push(part?.name ?? name);
    else if (points) broken.push(beside);
  }
  return broken;
}

/**
 * A Hangul file's in the form that is a ZIP (HWPX): its list of what it holds, its looks, its sections and its pictures,
 * and of the looks and the sections that list names, what is missing; none of one a password keeps shut.
 */
async function hangulPartsBroken(parts, there) {
  const list = there.get("meta-inf/manifest.xml");
  if (list && (await wordsOf(list)).includes("encryption-data")) return [];
  const broken = [];
  for (const part of parts) {
    if (/^Contents\/[^/]+\.(?:xml|hpf)$/iu.test(part.name) ? !(await xmlWhole(part)) : /^BinData\/./iu.test(part.name) && !(await asPut(part))) broken.push(part.name);
  }
  const holds = there.get("contents/content.hpf");
  if (!holds) return [...broken, "Contents/content.hpf"];
  if (broken.includes(holds.name)) return broken;
  for (const [, name] of (await wordsOf(holds)).matchAll(/\shref\s*=\s*["']([^"']*\b(?:header|section\d+)\.xml)["']/giu)) {
    if (!there.has(known(name)) && !there.has(known(`Contents/${name}`))) broken.push(name);
  }
  return broken;
}
