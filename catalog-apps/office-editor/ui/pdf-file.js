// Reads the PDF the spreadsheet engine makes, as far as Leafen's changes to
// it need: its cross-reference table and trailer, an object's body or
// stream, its pages in the order they print, and a content stream's tokens.
// A file this doesn't know — a cross-reference stream, an object it can't
// find — reads as null, and the engine's file is then left as it is.

/** The bytes as a string of one character each, so offsets and lengths stay the bytes'. */
export function byteText(bytes) {
  let text = "";
  for (let at = 0; at < bytes.length; at += 0x8000) text += String.fromCharCode(...bytes.subarray(at, at + 0x8000));
  return text;
}

/** A hex string's digits as UTF-16 code units. */
export function codeUnits(hex) {
  const digits = hex.replace(/\s+/gu, ""), units = [];
  for (let at = 0; at + 4 <= digits.length; at += 4) units.push(Number.parseInt(digits.slice(at, at + 4), 16));
  return units;
}

/**
 * A content stream's tokens: white space, a comment, a literal string
 * (taken whole, so what it holds is never read as an operator), a
 * dictionary's brackets, a hex string, an array's brackets, a name, or a
 * number or operator.
 */
export const contentTokens = () => /\s+|%[^\r\n]*|\((?:\\[\s\S]|[^\\()]|\((?:\\[\s\S]|[^\\()])*\))*\)|<<|>>|<[0-9A-Fa-f\s]*>|\[|\]|\/[^\s/<>()[\]{}%]*|[^\s/<>()[\]{}%]+/gu;

/** The objects the cross-reference table at `at` lists, by number: their offsets; and the trailer after it. */
export function readTable(text, at) {
  const offsets = new Map();
  const lines = /xref\s+/uy;
  lines.lastIndex = at;
  if (!lines.exec(text)) return null;
  let place = lines.lastIndex;
  const head = /(\d+)\s+(\d+)\s+/uy, entry = /(\d{10}) (\d{5}) ([nf])\s{1,2}/uy;
  for (;;) {
    head.lastIndex = place;
    const section = head.exec(text);
    if (!section) break;
    place = head.lastIndex;
    const first = Number(section[1]);
    for (let index = 0; index < Number(section[2]); index += 1) {
      entry.lastIndex = place;
      const found = entry.exec(text);
      if (!found) return null;
      place = entry.lastIndex;
      if (found[3] === "n" && !offsets.has(first + index)) offsets.set(first + index, Number(found[1]));
    }
  }
  const trailer = /trailer\s*<<([\s\S]*?)>>\s*startxref/uy;
  trailer.lastIndex = place;
  const found = trailer.exec(text);
  return found ? { offsets, trailer: found[1] } : null;
}

/** An object's body (what stands between "obj" and "endobj"), or for a stream its dictionary and data. */
export function readObject(text, offsets, number) {
  const at = offsets.get(number);
  if (at === undefined) return null;
  const head = /(\d+)\s+(\d+)\s+obj\b\s*/uy;
  head.lastIndex = at;
  const found = head.exec(text);
  if (!found || Number(found[1]) !== number) return null;
  const start = head.lastIndex, end = text.indexOf("endobj", start);
  if (end < 0) return null;
  const body = text.slice(start, end);
  const stream = /^(<<[\s\S]*?>>)\s*stream\r?\n/u.exec(body);
  if (!stream) return { body: body.trimEnd() };
  const length = /\/Length\s+(\d+)(?!\s+\d+\s+R)/u.exec(stream[1]);
  if (!length) return { body: body.trimEnd(), dictionary: stream[1], data: null };
  const from = start + stream[0].length;
  return { body: body.trimEnd(), dictionary: stream[1], data: text.slice(from, from + Number(length[1])) };
}

/**
 * The page objects' numbers in the order they print: the page tree's leaves
 * from the root's, depth first; empty where the tree can't be read.
 */
export function pageOrder(text, offsets, trailer) {
  const root = /\/Root\s+(\d+)\s+\d+\s+R/u.exec(trailer)?.[1];
  const pages = /\/Pages\s+(\d+)\s+\d+\s+R/u.exec(readObject(text, offsets, Number(root))?.body ?? "")?.[1];
  const order = [], seen = new Set();
  const visit = (number, depth) => {
    if (seen.has(number) || depth > 32) return;
    seen.add(number);
    const body = readObject(text, offsets, number)?.body ?? "";
    const kids = /\/Kids\s*\[([^\]]*)\]/u.exec(body);
    if (/\/Type\s*\/Page\b/u.test(body)) order.push(number);
    else if (kids) for (const kid of kids[1].matchAll(/(\d+)\s+\d+\s+R/gu)) visit(Number(kid[1]), depth + 1);
  };
  if (pages) visit(Number(pages), 0);
  return order;
}
