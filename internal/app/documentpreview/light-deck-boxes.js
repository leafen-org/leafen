// How a deck's text stands in its boxes in the light view (light-deck.js): as its editor has it, at the size its file has
// for it, and past the box where there is more of it than the box holds.
//
// What draws the deck here goes by its own count instead. Text of more lines than its box holds it makes smaller, or as
// small as it takes to be on one line where it is short: a title of two lines was half its size, and a label that ran on
// to a second line in the editor stayed on the first. A deck's own words for that (normAutofit) have the size its text
// was shrunk to where it was; most have none, as it needn't be. So a box that has no such size is said to have its text
// as it is, in the words that has it left alone, and a table is let grow with its rows.
const SHAPE = /<p:sp\b[\s\S]*?<\/p:sp>/gu;
const BOX = /<a:bodyPr\b([^>]*?)(?:\/>|>([\s\S]*?)<\/a:bodyPr>)/u;
const FIT = /<a:(norm|no|sp)Auto[Ff]it\b([^>]*?)(?:\/>|>[\s\S]*?<\/a:\1Auto[Ff]it>)/u;
const SIZED = /\s(?:fontScale|lnSpcReduction)="(?!100000"|100%"|0")/u;
const TITLE = /<p:ph\b[^>]*\stype="(?:title|ctrTitle)"/u;

const withSaid = (attributes, name, value) => (attributes.includes(`${name}="`) ? attributes : `${attributes.trimEnd()} ${name}="${value}"`);

/** A part of a deck's file with its boxes said so. A placeholder of one of its slides (`slide`) has what its layout says. */
export const boxesSaid = (xml, { slide = false } = {}) => xml.replace(SHAPE, (shape) => shape.replace(BOX, (box, attributes, inside = "") => {
  const [fit, kind, said] = FIT.exec(inside) ?? [];
  if (kind === "norm" && SIZED.test(said)) return box;
  if (!kind && slide && shape.includes("<p:ph")) return box;
  // A box that grows with its text is of the size it grew to in its file.
  if (kind === "sp") return `<a:bodyPr${withSaid(withSaid(attributes, "horzOverflow", "overflow"), "vertOverflow", "overflow")}>${inside}</a:bodyPr>`;
  // A title of one paragraph is still shrunk to be on one line, by a tenth at most, but where nothing goes past its sides:
  // nothing does, where its lines end at them.
  const sides = TITLE.test(shape) && !/\s(?:vert|wrap)="(?!horz"|square")/u.test(attributes) ? withSaid(attributes, "horzOverflow", "clip") : attributes;
  return `<a:bodyPr${sides}>${fit ? inside.replace(fit, "") : inside}<a:noAutofit/></a:bodyPr>`;
}));

/** Has the tables of a slide drawn grow with their text past the height their file has for them, none of it cut off. */
export function tablesWhole(slide) {
  for (const table of slide.querySelectorAll("table[style*='table-layout: fixed']")) table.parentElement.style.overflow = "visible";
}
