// The font a Hangul file's formulas are drawn in. rhwp writes a formula's
// letters, digits and signs in Hancom's own formula fonts, by the private code
// points those have them at, which no other font has: each came out a box. The
// Hangul Documents app has one that has them (its formula-font/), which the
// page takes on under those fonts' names as a file with a formula is read
// (read.ts), and which is put in a page's drawing taken as a picture, which
// has no font of the page's (pictures.ts).
import { readEngineFile } from "@leafen/shared-web/engineFiles";

const names = ["HyhwpEQ", "HancomEQN", "RHWP Hancom Legacy Equation", "Latin Modern Math"];
const written = new RegExp(`font-family="[^"]*\\b(?:${names.join("|")})\\b`, "iu");

let address = "";
let coming: Promise<string> | null = null;

/** Where the font is, by the app's package a Hangul file is read with. */
export const formulaFontAt = (at: string) => void (address = at);

/** Has the page draw formulas in it, once; answers it as a style that holds it whole, or "" without it: their letters are boxes, the rest as it is. */
export function formulaFont(): Promise<string> {
  const asked = (coming ??= (async () => {
    const answer = await readEngineFile(address);
    if (!answer.ok) throw new Error(`the formula font didn't come (${answer.status})`);
    const bytes = await answer.arrayBuffer();
    for (const face of await Promise.all(names.map((name) => new FontFace(name, bytes.slice(0)).load()))) document.fonts.add(face);
    const letters = Array.from(new Uint8Array(bytes), (byte) => String.fromCharCode(byte)).join("");
    return `<style>@font-face{font-family:"Leafen Formula";src:url(data:font/woff2;base64,${btoa(letters)}) format("woff2")}</style>`;
  })());
  return asked.catch(() => {
    if (coming === asked) coming = null;
    return "";
  });
}

/** A page's drawing with the font in it, once and by its own name, where it writes a formula. */
export async function withFormulaFont(svg: string): Promise<string> {
  const style = written.test(svg) ? await formulaFont() : "";
  if (!style) return svg;
  const named = new RegExp(names.join("|"), "giu");
  return svg.replace(/font-family="[^"]*"/gu, (family) => family.replace(named, "Leafen Formula")).replace(/<svg\b[^>]*>/u, (start) => start + style);
}
