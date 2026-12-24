// What whoever made a Hangul file holds back of it, saving it for distribution
// (hangulShut.js hangulHeld): it is read by everyone, someone who may change
// the page too, as what the editor saves of it would hold nothing back; its
// words aren't selected or copied, nor its pages printed, where they chose so.
// One it leaves to be printed is from here, as the editor isn't there to.
import { readPage, textOf } from "./hangulWords.js";
import { fontsCome, fontsIn } from "./page-fonts.js";

/** Holds back what is, of the pages drawn in `root` (style.css). */
export function holdBack(root, held) {
  root.dataset.held = ["copying", "printing"].filter((what) => held[what]).join(" ");
  if (held.copying) for (const what of ["copy", "cut", "contextmenu", "dragstart"]) root.addEventListener(what, (event) => event.preventDefault());
}

/** Why the file is read, to someone who would edit it, and what else is held back; "" where there is nothing to say. */
export const heldWords = (say, held, edits) =>
  held.copying ? (held.printing ? say.both : say.copying) : held.printing ? say.printing : edits ? say.changing : "";

const millimetres = (pixels) => (pixels / 96) * 25.4;

/** A page as a picture in an SVG of its size, sharp on paper, in the fonts it is read in. */
async function pictured(doc, at, { width, height }) {
  await fontsCome(fontsIn(doc.renderPageSvg(at)));
  const canvas = document.createElement("canvas");
  doc.renderPageToCanvas(at, canvas, 2);
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}">` +
    `<image href="${canvas.toDataURL("image/png")}" width="${width}" height="${height}"/></svg>`;
}

/** Letters that join, or stand on one another, which a drawing sets apart (hangulWords.js). */
const JOINING = /[\p{M}\p{Script=Arabic}\p{Script=Syriac}\p{Script=Mongolian}]/u;

/**
 * The file's pages for Leafen to print: its drawing, or a picture where its words may not be copied, which a PDF made of
 * the print would keep, where it has formulas, whose font a drawing doesn't take along, and for a page whose letters
 * join. A page is drawn at a time, the window answering between them.
 */
export async function pagesToPrint(doc, held) {
  const pictures = held.copying || (doc.getControls?.() ?? "").includes('"eqed"');
  const pages = [];
  for (let at = 0; at < doc.pageCount(); at += 1) {
    await new Promise((next) => setTimeout(next, at ? 0 : 30));
    const size = JSON.parse(doc.getPageInfo(at));
    pages.push({ svg: pictures || JOINING.test(textOf(readPage(doc, at))) ? await pictured(doc, at, size) : doc.renderPageSvg(at), width: millimetres(size.width), height: millimetres(size.height) });
  }
  return pages;
}
