// Shapes the letters a spreadsheet's print sets whose shape, order and place
// depend on their neighbours: Devanagari's joined consonants, the vowel sign
// written before the consonant it follows and the reph set above the
// consonant after it, and Thai's tone marks raised above a vowel above. The
// font's own rules (its GSUB and GPOS) choose and place their glyphs, as
// HarfBuzz (ui/vendor/harfbuzzjs, MIT) applies them; a piece of such letters
// set in one face (pdf-fonts.js) is set as HarfBuzz shaped it, each glyph at
// its place, and says the text it stands for in its words' order to a viewer
// that copies or searches it. Letters of other scripts are set as before,
// one glyph each from the font's map, and HarfBuzz is loaded only for a
// print that has letters to shape. Where it can't be loaded, those letters
// are set one glyph each too, as each stands alone.

import { allFaces } from "./pdf-embed.js";

/** The letters shaped: Devanagari and Thai. */
const shapedLetters = /[\p{Script=Devanagari}\p{Script=Thai}]/u;

/** Whether `letter` is shaped. */
export const isShaped = (letter) => shapedLetters.test(letter);

let loading = null;

/** HarfBuzz, loaded the first time a print needs it; null where it can't be (and tried again by the next). */
function harfBuzz() {
  loading ??= import("./vendor/harfbuzzjs-1.6.4/index.mjs").catch(() => {
    loading = null;
    return null;
  });
  return loading;
}

/**
 * Whether PDF text shows letters to shape in a hex string: a code unit of
 * Devanagari or Thai. Only the units of their blocks (09xx, 0Exx, A8xx) are
 * looked at, so a print of other letters is passed over quickly.
 */
function showsShaped(text) {
  for (const found of text.matchAll(/<([0-9A-Fa-f\s]*)>/gu)) {
    const digits = found[1].replace(/\s+/gu, "").toUpperCase();
    for (let at = 0; at + 4 <= digits.length; at += 4) {
      const block = digits.slice(at, at + 2);
      if ((block === "09" || block === "0E" || block === "A8") && isShaped(String.fromCharCode(Number.parseInt(digits.slice(at, at + 4), 16)))) return true;
    }
  }
  return false;
}

/**
 * Starts loading HarfBuzz for the PDF the engine printed, `bytes`, where it
 * shows letters to shape: while the fonts it is to be set in are read, the
 * first time a print needs them. (A hex string is ASCII, which the decoder
 * reads as it is.)
 */
export function shapingAhead(bytes) {
  try {
    if (showsShaped(new TextDecoder("latin1").decode(bytes))) void harfBuzz();
  } catch {
    // Loaded when it is needed, then.
  }
}

/** Each font's shaping, kept with the font (craft-host.js keeps those it read) for the next print. */
const shapers = new WeakMap();

/**
 * Gives each of `faces` (pdf-embed.js facesOf), and each bold face, whose
 * font was read with its file (`font.file`) `shape`, which shapes letters in
 * it — where a page of `pages` shows letters to shape and HarfBuzz loads.
 */
export async function shapeIn(faces, pages) {
  if (!faces || !pages.some((page) => page.content && showsShaped(page.content.data))) return;
  const hb = await harfBuzz();
  if (!hb) return;
  for (const face of allFaces(faces)) {
    if (!face.font.file || face.shape) continue;
    if (!shapers.has(face.font)) shapers.set(face.font, shaperOf(hb, face.font));
    face.shape = shapers.get(face.font);
  }
}

/**
 * Letters shaped in `font`: each glyph, the text it stands for (pdf-embed.js
 * maps it so) — the letters it was made from, a joined consonant's all of
 * its own; of several made from one letter, the one the font's map gives it,
 * else the first, the others none — where HarfBuzz sets it — its advance and
 * its offset across and up, in thousandths of the size — and the letters'
 * width so set.
 */
function shaperOf(hb, font) {
  let made = null;
  return (letters) => {
    made ??= (() => {
      const face = new hb.Face(new hb.Blob(font.file), 0);
      return { font: new hb.Font(face), scale: 1000 / face.upem };
    })();
    const buffer = new hb.Buffer();
    // Each glyph keeps the letter it was made from, though it moves before another, so it stands for that letter.
    buffer.setClusterLevel(hb.ClusterLevel.CHARACTERS);
    buffer.addCodePoints(letters.map((letter) => letter.codePointAt(0)));
    buffer.guessSegmentProperties();
    hb.shape(made.font, buffer);
    const infos = buffer.getGlyphInfos(), positions = buffer.getGlyphPositions(), { scale } = made;
    const glyphs = infos.map(({ codepoint, cluster }, index) => ({
      glyph: codepoint, cluster, text: "",
      advance: positions[index].xAdvance * scale, x: positions[index].xOffset * scale, y: positions[index].yOffset * scale,
    }));
    // A cluster's letters: those from its first to the next cluster's first.
    const starts = [...new Set(glyphs.map(({ cluster }) => cluster))].sort((a, b) => a - b);
    for (const [index, start] of starts.entries()) {
      const own = letters.slice(start, starts[index + 1] ?? letters.length).map((letter) => ({ letter, mapped: font.glyphOf(letter.codePointAt(0)) }));
      const theirs = glyphs.filter(({ cluster }) => cluster === start);
      // A glyph the font's map gives a letter stands for that letter; the first other one for the rest of the cluster's.
      for (const glyph of theirs) {
        const letter = own.find((one) => !one.taken && one.mapped === glyph.glyph);
        if (letter) [letter.taken, glyph.text] = [true, letter.letter];
      }
      const rest = theirs.find((glyph) => !glyph.text);
      if (rest) rest.text = own.filter((one) => !one.taken).map((one) => one.letter).join("");
    }
    return { glyphs, width: glyphs.reduce((sum, { advance }) => sum + advance, 0) };
  };
}

const decimal = (value) => String(Number(value.toFixed(3)));

/** Text as a PDF string in UTF-16, which an ActualText takes. */
const utf16 = (text) => `<FEFF${[...text].map((char) => {
  const code = char.codePointAt(0), hex = (value) => value.toString(16).toUpperCase().padStart(4, "0");
  return code > 0xffff ? hex(0xd800 + ((code - 0x10000) >> 10)) + hex(0xdc00 + ((code - 0x10000) & 0x3ff)) : hex(code);
}).join("")}>`;

/**
 * The operators that show shaped `glyphs` in `face` at `size`, between
 * `around`'s two (a bold run's outline): each glyph where HarfBuzz set it,
 * moved across by TJ's numbers and up or down by the text rise, set back
 * after; within a span whose ActualText is `text`, the letters in their
 * words' order (the glyphs aren't always).
 */
export function shownShaped(face, glyphs, size, text, around) {
  const hex = (glyph) => `<${face.font.cid(glyph).toString(16).toUpperCase().padStart(4, "0")}>`;
  const parts = [];
  let array = [], at = 0, pen = 0, rise = 0;
  const flush = () => {
    if (array.length) parts.push(`[${array.join(" ")}] TJ`);
    array = [];
  };
  for (const { glyph, advance, x, y } of glyphs) {
    if (y !== rise) {
      flush();
      parts.push(`${decimal((y * size) / 1000)} Ts`);
      rise = y;
    }
    // TJ's number moves what follows back by thousandths of the size.
    if (Math.abs(pen + x - at) >= 0.0005) array.push(decimal(at - pen - x));
    array.push(hex(glyph));
    at = pen + x + face.font.advance(glyph);
    pen += advance;
  }
  if (Math.abs(pen - at) >= 0.0005) array.push(decimal(at - pen));
  flush();
  if (rise) parts.push("0 Ts");
  return `/Span << /ActualText ${utf16(text)} >> BDC\n${around[0]}${parts.join("\n")}${around[1]}\nEMC`;
}
