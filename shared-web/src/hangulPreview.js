// The preview a Hangul file keeps of itself, which a folder's window, a
// window to open files in and what looks for words in files read without
// opening it: the first of its text, and a picture of its first page. The
// engine writes back the one an HWPX came with, whatever was changed since —
// the names and sums a person took out before they handed the file on were
// still in it —, and leaves a changed HWP without its picture, so what it wrote
// is given one of what the file is now. One a
// password keeps shut says nothing of itself outside of what the password
// opens. The office's editor and the screen a page's file opens in both save
// by it.
import { compoundFile } from "./compoundFile.js";
import { hangulShut } from "./hangulShut.js";
import { entriesOf, partOf, withParts } from "./zipParts.js";

/** How much of its text a file's preview has, as Hancom's own writes it. */
const MOST = 1023;
/** How tall its picture is. */
const TALL = 1024;
const LINE = "\r\n";

/** The picture of a file that has none: one clear point, as the engine writes it. */
const NOTHING = Uint8Array.from(atob("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR4nGNkYAAAAAUAAW9oZ7wAAAAASUVORK5CYII="), (letter) => letter.charCodeAt(0));

/**
 * The first of a text, gathered as it is read in its order: a paragraph a line, what is put in a paragraph — a box's
 * words, a table — after its own, and a table's row a line of its cells, each in <>. `skip` opens what isn't in the text
 * where it stands: a header, a note, a memo.
 */
function firstWords() {
  const top = { kind: "text", own: "", below: [] }, open = [top];
  let had = 0, skipped = 0;
  return {
    full: () => open.length === 1 && had >= MOST,
    open(kind) {
      open.push({ kind, own: "", below: [] });
      if (kind === "skip") skipped += 1;
    },
    says(words) {
      if (skipped) return;
      const paragraph = open.filter(({ kind }) => kind === "paragraph").at(-1);
      if (paragraph) (paragraph.own += words), (had += words.length);
    },
    close() {
      const { kind, own, below } = open.pop(), into = open.at(-1);
      if (kind === "skip") skipped -= 1;
      else if (kind === "cell") into.own += `<${below.join(" ")}>`;
      else into.below.push(...(kind === "row" || (kind === "paragraph" && (own || !below.length)) ? [own] : []), ...below);
    },
    text() {
      const words = top.below.join(LINE);
      // Never half of a letter that takes two.
      return words.slice(0, /[\uD800-\uDBFF]/u.test(words[MOST - 1] ?? "") ? MOST - 1 : MOST);
    },
  };
}

/** What stands in an HWPX's sections, by its element's name: what holds text, and what is said of it by the way. */
const kinds = {
  p: "paragraph", tbl: "table", tr: "row", tc: "cell",
  header: "skip", footer: "skip", footNote: "skip", endNote: "skip", hiddenComment: "skip", fieldBegin: "skip", compose: "skip", dutmal: "skip",
};
const letters = { lineBreak: LINE, tab: "\t", nbSpace: " ", fwSpace: " ", hyphen: "-" };
const entities = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'" };
const unescaped = (text) => text.replace(/&(?:#(\d+)|#x([\da-f]+)|(\w+));/giu, (all, ten, sixteen, name = "") =>
  (ten || sixteen ? String.fromCodePoint(ten ? Number(ten) : Number.parseInt(sixteen ?? "", 16)) : entities[name] ?? all));

/** Reads an HWPX's section into `words`, till those are full. */
function readSection(xml, words) {
  let inText = 0;
  for (const [, closes, name, alone, text] of xml.matchAll(/<(\/?)(?:\w+:)?(\w+)(?:\s[^>]*?)?(\/?)>|([^<]+)/gu)) {
    if (words.full()) return;
    if (text !== undefined) {
      if (inText) words.says(unescaped(text));
    } else if (name === "t" && !alone) inText += closes ? -1 : 1;
    else if (inText && letters[name] && !closes) words.says(letters[name]);
    else if (kinds[name] && !alone) (closes ? words.close() : words.open(kinds[name]));
  }
}

/** A record of an HWP's section by its number: what a paragraph is, its text, what is put in it, a list of paragraphs and a table. */
const PARAGRAPH = 66, TEXT = 67, PUT = 71, LIST = 72, SHAPE = 76, TABLE = 77;

/** An HWP's section's records, each with those under it, a paragraph of the text at a time. */
function* paragraphsOf(section) {
  const view = new DataView(section.buffer, section.byteOffset, section.byteLength);
  let paragraph = null, open = [];
  for (let at = 0; at + 4 <= section.length;) {
    const said = view.getUint32(at, true), level = (said >>> 10) & 0x3ff;
    let length = said >>> 20;
    at += 4;
    if (length === 0xfff) (length = view.getUint32(at, true)), (at += 4);
    const record = { kind: said & 0x3ff, data: section.subarray(at, at + length), under: [] };
    at += length;
    if (level === 0) {
      if (paragraph) yield paragraph;
      (paragraph = record), (open = [record]);
    } else {
      open.length = Math.min(open.length, level);
      open.at(-1)?.under.push(record);
      open.push(record);
    }
  }
  if (paragraph) yield paragraph;
}

/** What a paragraph's letter under 32 is: one alone that reads so, or the start of eight that stand for what is put there. */
const alone = new Map([[0, ""], [10, LINE], [13, ""], [24, "-"], [25, ""], [26, ""], [27, ""], [28, ""], [29, ""], [30, " "], [31, " "]]);

function lettersOf(data) {
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  let words = "";
  for (let at = 0; at + 2 <= data.length;) {
    const letter = view.getUint16(at, true);
    words += letter > 31 ? String.fromCharCode(letter) : alone.get(letter) ?? (letter === 9 ? "\t" : "");
    at += letter > 31 || alone.has(letter) ? 2 : 16;
  }
  return words;
}

function readParagraph({ under }, words) {
  words.open("paragraph");
  for (const { kind, data } of under) if (kind === TEXT) words.says(lettersOf(data));
  for (const { kind, data, under: put } of under) {
    const what = kind === PUT ? String.fromCharCode(...data.subarray(0, 4)).split("").reverse().join("") : "";
    if (what === "tbl ") readTable(put, words);
    else if (what === "gso ") readShape(put, words);
  }
  words.close();
}

/** A box's words, or those of each of the shapes put together in one. */
function readShape(records, words) {
  for (const one of records) {
    if (one.kind === SHAPE) readShape(one.under, words);
    else if (one.kind === PARAGRAPH) readParagraph(one, words);
  }
}

/** A table's cells, each a list that says its column and its row, with its paragraphs after it; what comes before the table's own record is its caption. */
function readTable(records, words) {
  let table = false, row = -1, cell = false;
  words.open("table");
  for (const one of records) {
    if (one.kind === TABLE) table = true;
    else if (one.kind === LIST && table) {
      if (cell) words.close();
      const its = one.data[10] | one.data[11] << 8;
      if (its !== row) {
        if (row >= 0) words.close();
        words.open("row");
        row = its;
      }
      words.open("cell");
      cell = true;
    } else if (one.kind === PARAGRAPH) readParagraph(one, words);
  }
  if (cell) words.close();
  if (row >= 0) words.close();
  words.close();
}

const numbered = (name) => Number(/\d+/u.exec(name)?.[0] ?? 0);
const inOrder = (names) => names.sort((a, b) => numbered(a) - numbered(b));

/** The words of the preview made last, of the one file its page has open. */
let lastWords = "";

/** An HWP: a compound file. Shut or not, its preview is there for anyone to read. Its words are read, but where they are `given`. */
async function anewHwp(bytes, shut, picture, given) {
  const file = compoundFile(bytes), words = firstWords();
  if (!shut && given === undefined) {
    const packed = Boolean((file.read("FileHeader")?.[36] ?? 0) & 1);
    for (const name of inOrder(file.names("BodyText"))) {
      if (words.full()) break;
      const kept = file.read(name, "BodyText");
      const section = await partOf(kept, { name, at: 0, length: kept.length, packed, crc: 0, size: 0 });
      for (const paragraph of paragraphsOf(section)) {
        if (words.full()) break;
        if (paragraph.kind === PARAGRAPH) readParagraph(paragraph, words);
      }
    }
  }
  const text = (given ?? words.text()) || LINE, said = new DataView(new ArrayBuffer(text.length * 2));
  for (let at = 0; at < text.length; at += 1) said.setUint16(at * 2, text.charCodeAt(at), true);
  lastWords = text;
  return file.with(new Map([["PrvText", new Uint8Array(said.buffer)], ["PrvImage", picture]]));
}

const TEXTS = "Preview/PrvText.txt", PICTURE = "Preview/PrvImage.png";

/** An HWPX: a ZIP. One that is shut has its preview shut with the rest, for the password's own to read: it goes without. */
async function anewHwpx(bytes, shut, picture, given) {
  const entries = entriesOf(bytes);
  if (!entries) throw new Error("an HWPX that isn't a ZIP");
  const read = async (name) => new TextDecoder().decode(await partOf(bytes, entries.find((entry) => entry.name === name)));
  const written = (text) => new TextEncoder().encode(text);
  if (shut) {
    const made = new Map([[TEXTS, null], [PICTURE, null]]);
    const listed = "META-INF/manifest.xml", start = "META-INF/container.xml";
    made.set(listed, written((await read(listed)).replace(/<((?:\w+:)?file-entry)\b[^>]*\bfull-path="Preview\/[^"]*"[^>]*?(?:\/>|>.*?<\/\1>)/gsu, "")));
    made.set(start, written((await read(start)).replace(/<((?:\w+:)?rootfile)\b[^>]*\bfull-path="Preview\/[^"]*"[^>]*?(?:\/>|>.*?<\/\1>)/gsu, "")));
    return withParts(bytes, entries, made);
  }
  if (given !== undefined) return withParts(bytes, entries, new Map([[TEXTS, written(given || LINE)], [PICTURE, picture]]), true);
  const words = firstWords();
  for (const name of inOrder(entries.map((entry) => entry.name).filter((name) => /^Contents\/section\d+\.xml$/u.test(name)))) {
    if (words.full()) break;
    readSection(await read(name), words);
  }
  lastWords = words.text() || LINE;
  return withParts(bytes, entries, new Map([[TEXTS, written(lastWords)], [PICTURE, picture]]));
}

/**
 * A Hangul file as its engine wrote it, with the preview of what is in it now: `page` gives its first page as the engine
 * draws it, an SVG with the fonts it needs in it; without it, or where that can't be drawn, the preview has no picture.
 * `imageOf` makes an image of that drawing, where it isn't one as it is. The file as it was written where it can't be
 * read here: it is saved all the same.
 */
export async function withPreview(bytes, page, imageOf = imageAsItIs) {
  try {
    const shut = Boolean(await hangulShut(bytes));
    const picture = (!shut && page && (await page().then((svg) => pictureOf(svg, imageOf)).catch(() => null))) || NOTHING;
    return await (bytes[0] === 0x50 && bytes[1] === 0x4b ? anewHwpx : anewHwp)(bytes, shut, picture);
  } catch {
    return bytes;
  }
}

/**
 * The same as the file's page is left, when nothing can be waited for, reading a part of it neither: its words are those
 * of the preview made last, none where none was, and it has no picture. One a password keeps shut (`shut`) is answered
 * only where its preview says nothing of it; an HWPX's is shut with the rest.
 */
export async function withPreviewAtOnce(bytes, shut) {
  const zipped = bytes[0] === 0x50 && bytes[1] === 0x4b;
  if (zipped && shut) return bytes;
  return (zipped ? anewHwpx : anewHwp)(bytes, shut, NOTHING, shut ? "" : lastWords).catch(() => (shut ? null : bytes));
}

/** The most of a drawing a picture is made of: a page of large photographs would hold the window as someone types in it. */
const HEAVY = 4_000_000;
/** The page drawn last, and its picture: a file is written again and again as it is typed in, further down most often. */
let last = { svg: "", picture: null };

/** A page's picture, a PNG. */
async function pictureOf(svg, imageOf) {
  if (!svg || svg.length > HEAVY) return null;
  if (last.svg !== svg) last = { svg, picture: drawn(svg, imageOf) };
  return last.picture;
}

/** The fonts the engine writes a formula's letters in, by code points no other font has them at: a drawing with one has none of them in it. */
export const formulaFonts = ["HyhwpEQ", "HancomEQN", "RHWP Hancom Legacy Equation", "Latin Modern Math"];
const formula = new RegExp(`font-family="[^"]*\\b(?:${formulaFonts.join("|")})\\b`, "iu");

/** A page's drawing as an image, with nothing put in it; none of one with a formula, whose letters would all be boxes. */
async function imageAsItIs(svg) {
  if (formula.test(svg)) return null;
  const image = new Image();
  image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
  await image.decode();
  return image;
}

async function drawn(svg, imageOf) {
  const image = await imageOf(svg);
  if (!image) return null;
  const canvas = document.createElement("canvas");
  canvas.height = TALL;
  canvas.width = Math.max(1, Math.round((image.width * TALL) / image.height));
  const context = canvas.getContext("2d");
  context.imageSmoothingQuality = "high";
  context.fillStyle = "white"; // check-colors: data — the file's own page
  context.fillRect(0, 0, canvas.width, canvas.height);
  context.drawImage(image, 0, 0, canvas.width, canvas.height);
  const blob = await new Promise((done) => canvas.toBlob(done, "image/png"));
  return blob && new Uint8Array(await blob.arrayBuffer());
}
