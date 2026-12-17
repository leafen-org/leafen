// The fonts the spreadsheet's PDF embeds (pdf-fonts.js): each face a print
// sets letters in, the part of it its text draws — the font program with
// those glyphs (cff-font.js subsetProgram), the widths it sets them at and a
// map back to the text they stand for, so a viewer copies and searches the
// text it shows.

import { subsetProgram } from "./cff-font.js";
import { byteText } from "./pdf-file.js";

/** The resource names of the first embedded font and its bold face; the others take their place in the list after them. */
const EMBEDDED = "LeafenLetters", EMBEDDED_BOLD = "LeafenLettersBold";

/**
 * The faces a print may set letters in, in the order a letter looks for
 * itself in them: each font read (cff-font.js readFont), with the glyphs it
 * sets and its resource name, and its bold face where `bolds` has it at the
 * same place.
 */
export function facesOf(fonts, bolds) {
  return fonts.map((font, index) => {
    const face = { font, glyphs: new Map(), name: `${EMBEDDED}${index || ""}`, bold: null };
    if (bolds[index]) face.bold = { font: bolds[index], glyphs: new Map(), name: `${EMBEDDED_BOLD}${index || ""}`, isBold: true };
    return face;
  });
}

/** The faces, each regular face before its bold one. */
export const allFaces = (faces) => faces.flatMap((face) => [face, face.bold].filter(Boolean));

/**
 * The text of a map from each glyph's CID to the text it stands for; a glyph
 * that stands for none (one of several a shaped letter is drawn with,
 * pdf-shaping.js) to no text, so that a viewer doesn't take its CID for one.
 */
function toUnicode(font, glyphs) {
  const pairs = [...glyphs].map(([glyph, text]) => [font.cid(glyph), text]).sort((a, b) => a[0] - b[0]);
  const hex = (value, digits) => value.toString(16).toUpperCase().padStart(digits, "0");
  let blocks = "";
  for (let at = 0; at < pairs.length; at += 100) {
    const block = pairs.slice(at, at + 100);
    blocks += `${block.length} beginbfchar\n${block.map(([cid, text]) => `<${hex(cid, 4)}> <${[...text].map((char) => {
      const code = char.codePointAt(0);
      return code > 0xffff ? hex(0xd800 + ((code - 0x10000) >> 10), 4) + hex(0xdc00 + ((code - 0x10000) & 0x3ff), 4) : hex(code, 4);
    }).join("")}>`).join("\n")}\nendbfchar\n`;
  }
  return "/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n"
    + "/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n"
    + `${blocks}endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend`;
}

/** Bytes compressed as a PDF's Flate filter reads them. */
export async function deflated(bytes) {
  const stream = new Blob([bytes]).stream().pipeThrough(new CompressionStream("deflate"));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

/** A face's program and text map, compressed; null for a face that sets no glyph. */
export async function subsetOf(face) {
  return face.glyphs.size ? {
    program: await deflated(subsetProgram(face.font, face.glyphs.keys())),
    text: await deflated(new TextEncoder().encode(toUnicode(face.font, face.glyphs))),
  } : null;
}

/** An embedded face's objects from `number` on: Type0 font, descendant font, descriptor, program and text map. */
export function embeddedObjects({ font, glyphs, isBold }, streams, number) {
  const cids = [...glyphs.keys()].map((glyph) => [font.cid(glyph), font.advance(glyph)]).sort((a, b) => a[0] - b[0]);
  let widths = "";
  for (let at = 0; at < cids.length;) {
    let end = at + 1;
    while (end < cids.length && cids[end][0] === cids[end - 1][0] + 1) end += 1;
    widths += `${cids[at][0]} [${cids.slice(at, end).map(([, width]) => width).join(" ")}] `;
    at = end;
  }
  // A subset's name: six capitals of its glyphs, then the font's.
  let hash = 2166136261;
  for (const [cid] of cids) hash = Math.imul(hash ^ cid, 16777619) >>> 0;
  let tag = "";
  for (let index = 0; index < 6; index += 1, hash = Math.floor(hash / 26)) tag += String.fromCharCode(65 + (hash % 26));
  const base = `${tag}+${font.name}`;
  return [
    [number, `<< /Type /Font /Subtype /Type0 /BaseFont /${base} /Encoding /Identity-H /DescendantFonts [${number + 1} 0 R] /ToUnicode ${number + 4} 0 R >>`],
    [number + 1, `<< /Type /Font /Subtype /CIDFontType0 /BaseFont /${base} /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor ${number + 2} 0 R /DW 1000 /W [${widths.trimEnd()}] >>`],
    [number + 2, `<< /Type /FontDescriptor /FontName /${base} /Flags 4 /FontBBox [${font.box.join(" ")}] /ItalicAngle 0 /Ascent ${font.ascent} /Descent ${font.descent} /CapHeight ${font.capHeight} /StemV ${isBold ? "140 /FontWeight 700" : 80} /FontFile3 ${number + 3} 0 R >>`],
    [number + 3, `<< /Subtype /CIDFontType0C /Filter /FlateDecode /Length ${streams.program.length} >>\nstream\n${byteText(streams.program)}\nendstream`],
    [number + 4, `<< /Filter /FlateDecode /Length ${streams.text.length} >>\nstream\n${byteText(streams.text)}\nendstream`],
  ];
}
