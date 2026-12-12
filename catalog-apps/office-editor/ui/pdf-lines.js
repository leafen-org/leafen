// Where a line of the spreadsheet's PDF goes once some of its runs are set in
// a font of their own widths. The engine places each cell's line from the
// widths it measured — every letter of its Chinese-collection font a full
// em — so a line that is narrower now moves as far as its cell's alignment
// asks: none for a left-aligned one, all of it for a right-aligned one, half
// for a centred one. The alignment is read back from where the engine put the
// line in its cell (the clip around it) and how wide it measured it: its
// standard fonts' letters at their published widths (the printable ASCII
// ones here; another letter makes the width a range) and those of a font
// whose widths the file gives at those. The underline and the
// strikethrough the engine draws right after a line's text, from where it
// started the line to the end it measured, go with the text: as far as it
// moved, and as much shorter as it came out.

/** The padding the engine leaves between a cell's side and its text. */
const PADDING = 1.5;

/**
 * The printable ASCII letters' widths (32 to 126), two base-36 digits each,
 * of the standard fonts the engine sets text in: the numbers of Adobe's
 * Core 14 AFM font metrics (Copyright (c) 1985, 1987, 1989, 1990, 1997 Adobe
 * Systems Incorporated), which may be used, copied and distributed for any
 * purpose and without charge; no font file.
 */
const widths = {
  Helvetica: "7q7q9vfgfgopij5b9999atg87q997q7qfgfgfgfgfgfgfgfgfgfg7q7qg8g8g8fgs7ijijk2k2ijgzlmk27qdwijfgn5k2lmijlmk2ijgzk2ijq8ijijgz7q7q7qd1fg99fgfgdwfgfg7qfgfg6666dw66n5fgfgfgfg99dw7qfgdwk2dwdwdw9a789ag8",
  "Helvetica-Bold": "7q99d6fgfgopk26m9999atg87q997q7qfgfgfgfgfgfgfgfgfgfg9999g8g8g8gzr3k2k2k2k2ijgzlmk27qfgk2gzn5k2lmijlmk2ijgzk2ijq8ijijgz997q99g8fg99fggzfggzfg99gzgz7q7qfg7qopgzgzgzgzatfg99gzfglmfgfgdwat7satg8",
  "Times-Roman": "6y99bcdwdwn5lm509999dwfo6y996y7qdwdwdwdwdwdwdwdwdwdw7q7qfofofoccplk2ijijk2gzfgk2k299atk2gzopk2k2fgk2ijfggzk2k2q8k2k2gz997q99d1dw99ccdwccdwcc99dwdw7q7qdw7qlmdwdwdwdw99at7qdwdwk2dwdwccdc5kdcf1",
  "Times-Bold": "6y99ffdwdwrsn57q9999dwfu6y996y7qdwdwdwdwdwdwdwdwdwdw9999fufufudwpuk2ijk2k2ijgzlmlmatdwlmijq8k2lmgzlmk2fgijk2k2rsk2k2ij997q99g5dw99dwfgccfgcc99dwfg7q99fg7qn5fgdwfgfgccat99fgdwk2dwdwccay64ayeg",
  "Times-Italic": "6y99bodwdwn5lm5y9999dwir6y996y7qdwdwdwdwdwdwdwdwdwdw9999iririrdwpkgzgzijk2gzgzk2k299ccijfgn5ijk2gzk2gzdwfgk2gzn5gzfgfgat7qatbqdw99dwdwccdwcc7qdwdw7q7qcc7qk2dwdwdwdwatat7qdwccijccccatb47nb4f1",
  "Times-BoldItalic": "6yatffdwdwn5lm7q9999dwfu6y996y7qdwdwdwdwdwdwdwdwdwdw9999fufufudwn4ijijijk2ijijk2lmatdwlmijgzopk2k2gzk2ijfggzk2ijopijgzgz997q99fudw99dwdwccdwcc99dwfg7q7qdw7qlmfgdwdwdwatat7qfgccijdwccat9o649ofu",
};
const sameAs = { "Helvetica-Oblique": "Helvetica", "Helvetica-BoldOblique": "Helvetica-Bold" };

/**
 * How wide a standard font's string is, in thousandths of its size: the
 * least and the most it can be (the same when every letter is known).
 */
export function standardWidth(font, codes) {
  if (/^Courier/u.test(font)) return [codes.length * 600, codes.length * 600];
  const table = widths[sameAs[font] ?? font];
  let least = 0, most = 0;
  for (const code of codes) {
    if (table && code >= 32 && code <= 126) {
      const width = Number.parseInt(table.slice((code - 32) * 2, (code - 32) * 2 + 2), 36);
      least += width;
      most += width;
    } else {
      least += 150;
      most += 1100;
    }
  }
  return [least, most];
}

/**
 * How wide a string of a simple font is whose widths the file gives
 * (`first`, the code of the first, and `widths`), in thousandths of its
 * size: the least and the most it can be, a code outside them taken as
 * standardWidth takes a letter it doesn't know.
 */
export function givenWidth({ first, widths }, codes) {
  let least = 0, most = 0;
  for (const code of codes) {
    const width = widths[code - first];
    least += Number.isFinite(width) ? width : 150;
    most += Number.isFinite(width) ? width : 1100;
  }
  return [least, most];
}

/**
 * How far a line moves: `x` where the engine started it, `clip` its cell
 * ([left, right]), `measured` the least and most width the engine gave it
 * and `narrower` how much narrower it is now (all in points); 0 when its
 * alignment doesn't show.
 */
export function lineShift({ x, clip, measured: [least, most], narrower }) {
  if (!clip || !narrower) return 0;
  const [left, right] = clip, near = (a, b) => Math.abs(a - b) < 0.05;
  if (near(x - left, PADDING)) return 0;
  // The width the line would have, aligned right or centred.
  const fits = (width) => width >= least - 0.05 && width <= most + 0.05;
  const asRight = right - PADDING - x, asCentred = left + right - 2 * x;
  const isRight = fits(asRight), isCentred = fits(asCentred);
  if (isRight && isCentred) {
    const guess = (least + most) / 2;
    return Math.abs(asRight - guess) <= Math.abs(asCentred - guess) ? narrower : narrower / 2;
  }
  return isRight ? narrower : isCentred ? narrower / 2 : 0;
}

/**
 * Where a straight line the engine drew after a text object goes now: its
 * ends `from` and `to` ([x, y], in points) and the lines of that text
 * object that moved or narrowed (`lines`: each with `x` and `y` where the
 * engine started it, its font `size`, the width it `measured`, and the
 * `shift` and how much `narrower` it came out). The line is one of theirs
 * where it starts where the engine started that text, runs as long as the
 * engine measured it and lies within half its size of its baseline (an
 * underline below it, a strikethrough above); the [start, end] it has with
 * the text as it is set now, or null for another line.
 */
export function lineAlong(lines, [x1, y1], [x2, y2]) {
  if (y1 !== y2 || !(x2 > x1)) return null;
  let along = null, off = Infinity;
  for (const one of lines) {
    const [least, most] = one.measured, length = x2 - x1, distance = Math.abs(y1 - one.y);
    if (Math.abs(x1 - one.x) > 0.005 || length < least - 0.05 || length > most + 0.05 || distance > one.size / 2 || distance >= off) continue;
    along = one;
    off = distance;
  }
  return along && [x1 + along.shift, x2 + along.shift - along.narrower];
}

/** A literal string's bytes (what stands between its parentheses). */
export function literalBytes(literal) {
  const codes = [];
  for (let at = 0; at < literal.length; at += 1) {
    const char = literal[at];
    if (char !== "\\") {
      codes.push(char.charCodeAt(0) & 0xff);
      continue;
    }
    at += 1;
    const next = literal[at];
    const octal = /^[0-7]{1,3}/u.exec(literal.slice(at));
    if (octal) {
      codes.push(Number.parseInt(octal[0], 8) & 0xff);
      at += octal[0].length - 1;
    } else if (next === "\r" || next === "\n") {
      if (next === "\r" && literal[at + 1] === "\n") at += 1;
    } else codes.push({ n: 10, r: 13, t: 9, b: 8, f: 12 }[next] ?? next.charCodeAt(0));
  }
  return codes;
}
