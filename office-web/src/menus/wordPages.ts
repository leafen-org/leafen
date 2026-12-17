// Insert › Page elements of a Word file, as Google Docs' (word.ts): the
// table of contents in its three looks, a cross-reference and the refreshing
// of them all, and the page numbers in their four places with the pages'
// count.
import { choices } from "./wordObjects";
import { quietly, type Do, type Doing, type Line } from "./types";

/**
 * A table of contents, as the original's three tiles: black entries with their page numbers at the right, the same
 * joined to them by dots, or blue links without numbers — each entry a link to its heading, and no title over them.
 * How its entries look is the document's TOC styles', as Word keeps it.
 */
const contents = (numbers: boolean, dots: boolean): Do => async (doing) => {
  await doing.run("references.toc", { pageNumbers: numbers, rightAlign: numbers, tabLeader: dots ? "dot" : "none", hyperlinks: true, title: "" });
  for (const style of ["TOC1", "TOC2", "TOC3"]) {
    await quietly(doing)("styles.modify", { style, chr: numbers ? { color: "auto", underline: "none" } : { color: "1155CC", underline: "single" } }).catch(() => undefined); // check-colors: data (the document's own colour, the original's links')
  }
};
export const contentsLine: Line = {
  label: "insert.contents",
  sub: [{ label: "insert.contents", drawn: { columns: 3, tiles: [
    { label: "toc.numbers", picture: "tocNumbers", do: contents(true, false) },
    { label: "toc.dots", picture: "tocDots", do: contents(true, true) },
    { label: "toc.links", picture: "tocLinks", do: contents(false, false) },
  ] } }],
};

/** Insert › Page elements › Cross-reference: to a heading, a bookmark or a caption, as its text, page or number. */
const crossReference: Do = (doing) => doing.ask({
  title: "insert.crossReference",
  fields: [
    { name: "to", label: "ask.referTo", kind: "choice", value: "heading", choices: choices([["heading", "ref.heading"], ["bookmark", "ref.bookmark"], ["figure", "ref.figure"], ["table", "ref.table"]]) },
    { name: "target", label: "ask.target" },
    { name: "show", label: "ask.show", kind: "choice", value: "text", choices: choices([["text", "ref.showText"], ["page", "ref.showPage"], ["number", "ref.showNumber"]]) },
  ],
  press: "ask.insert",
  then: (values) => doing.run("insert.crossReference", values),
});
/** As the original's: putting one in, and refreshing all of them — the document's fields, wherever they are. */
export const crossReferenceLine: Line = {
  label: "insert.crossReference",
  sub: [{ label: "insert.crossReferenceIn", do: crossReference }, { label: "insert.crossReferencesRefresh", do: (doing) => doing.run("references.updateFields", { all: true }) }],
};

type Section = { titlePage?: boolean };
/**
 * A page number at the head or foot of the pages, at the right as the original puts it; from the second page on, the
 * first page's own header and footer left without it (Word's different first page), from the first, the same on all.
 */
const numbered = (head: boolean, second: boolean): Do => async (doing) => {
  const { titlePage } = ((await doing.run("layout.section", {})) ?? {}) as Section;
  if (Boolean(titlePage) !== second) await doing.run("layout.differentFirstPage");
  await doing.run("insert.pageNumber", { position: head ? "top" : "bottom", align: "right" });
};
/** Page numbers' More options, as Format › Page numbers opens it too: how they are written and where they start. */
export const numberFormat: Do = (doing: Doing) => doing.ask({
  title: "insert.numberFormat",
  fields: [
    { name: "format", label: "ask.format", kind: "choice", value: "decimal", choices: [["decimal", "1, 2, 3"], ["lowerRoman", "i, ii, iii"], ["upperRoman", "I, II, III"], ["lowerLetter", "a, b, c"], ["upperLetter", "A, B, C"]].map(([value, label]) => ({ value, label })) },
    { name: "start", label: "ask.startAt", kind: "number", least: 0, most: 9999, optional: true },
  ],
  then: ({ format, start }) => doing.run("layout.pageNumberFormat", { format, ...(start ? { start: Number(start) } : {}) }),
});
/** Insert › Page elements › Page numbers, as the original's: four tiles, more options, and the count of the pages. */
export const pageNumbers: Line[] = [
  { label: "insert.pageNumbers", drawn: { columns: 2, tiles: [
    { label: "number.headerAll", picture: "headerAll", do: numbered(true, false) },
    { label: "number.headerSecond", picture: "headerSecond", do: numbered(true, true) },
    { label: "number.footerAll", picture: "footerAll", do: numbered(false, false) },
    { label: "number.footerSecond", picture: "footerSecond", do: numbered(false, true) },
  ] } },
  { label: "insert.pageNumberOptions", do: numberFormat },
  "line",
  { label: "insert.pageCount", do: (doing) => doing.run("insert.field", { instr: "NUMPAGES", result: "1" }) },
];