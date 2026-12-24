// What changed in a Hangul file's version against the one before it, marked on
// it as a document's are (showEdits.ts): the words put in in their author's
// colour over a tint of it, those taken out struck through where they were.
// rhwp draws a page as one picture, which no words can be put in after it, so
// they are put in a copy of the version that rhwp lays out anew, with rhwp's
// own calls: its pages stand in the place of the version's own while the
// changes are highlighted, and only there.
import { editsOf, type Edit } from "./edits";
import { holdBack } from "./heldBack";
import { drawPages, hangulFile, type HangulFile } from "./read";
import type { Shown, Version } from "./showEdits";

type Step = { controlIndex: number; cellIndex: number; cellParaIndex: number };
/** A paragraph of the text, or with a path one in a table's cell or a text box that stands in the text's paragraph. */
type Place = { section: number; para: number; path?: Step[] };
/** With its words, and the box it is in, told the same way in any version (edits.ts). */
type Paragraph = Place & { text: string; box: string };
type Run = { secIdx: number; paraIdx: number; charStart: number; charX: number[]; x: number; y: number; h: number; parentParaIdx?: number; cellPath?: Step[] };
type Rect = { pageIndex: number };

/** rhwp's calls for reading a file's paragraphs and writing in it, by their places (rhwp.js). */
type Written = HangulFile & {
  getSectionCount: () => number;
  getParagraphCount: (section: number) => number;
  getParagraphLength: (section: number, para: number) => number;
  getTextRange: (section: number, para: number, from: number, count: number) => string;
  getCellParagraphLengthByPath: (section: number, para: number, path: string) => number;
  getTextInCellByPath: (section: number, para: number, path: string, from: number, count: number) => string;
  getControlTextPositions: (section: number, para: number) => string;
  getControls: () => string;
  getPageTextLayout: (page: number) => string;
  getPageInfo: (page: number) => string;
  getCursorRect: (section: number, para: number, at: number) => string;
  getCursorRectByPath: (section: number, para: number, path: string, at: number) => string;
  insertText: (section: number, para: number, at: number, text: string) => string;
  insertTextInCellByPath: (section: number, para: number, path: string, at: number, text: string) => string;
  applyCharFormat: (section: number, para: number, from: number, to: number, look: string) => string;
  applyCharFormatInCellByPath: (section: number, para: number, path: string, from: number, to: number, look: string) => string;
  insertParagraph: (section: number, para: number) => string;
  splitParagraph: (section: number, para: number, at: number) => string;
  splitParagraphInCellByPath: (section: number, para: number, path: string, at: number) => string;
  beginBatch: () => void;
  endBatch: () => void;
  free: () => void;
};

/** Lets the page answer what is pressed meanwhile. */
const breath = () => new Promise((resolve) => window.setTimeout(resolve));
/** rhwp counts letters, not the two halves some are kept in here. */
const count = (text: string) => [...text].length;

/** A file's paragraphs with words, in order, each table's cells and text box's after the paragraph it stands in; of a cell with none its first. */
async function paragraphsOf(doc: Written): Promise<Paragraph[]> {
  // What stands in cells and boxes is told by the pages as they are laid out, read only where there is any.
  const inside = new Map<string, Step[][]>();
  if (/"(?:tbl|gso)"/u.test(doc.getControls())) {
    const seen = new Set<string>();
    for (let page = 0; page < doc.pageCount(); page++) {
      if (page % 20 === 19) await breath();
      for (const { secIdx, parentParaIdx, cellPath } of (JSON.parse(doc.getPageTextLayout(page)) as { runs?: Run[] }).runs ?? []) {
        if (parentParaIdx === undefined || !cellPath?.length) continue;
        const [holder, path] = [`${secIdx}:${parentParaIdx}`, JSON.stringify(cellPath)];
        if (seen.has(`${holder}:${path}`)) continue;
        seen.add(`${holder}:${path}`);
        const held = inside.get(holder);
        if (held) held.push(cellPath);
        else inside.set(holder, [cellPath]);
      }
    }
  }
  const all: Paragraph[] = [];
  let boxes = 0;
  for (let section = 0; section < doc.getSectionCount(); section++) {
    for (let para = 0; para < doc.getParagraphCount(section); para++) {
      const text = doc.getTextRange(section, para, 0, doc.getParagraphLength(section, para));
      if (text.trim()) all.push({ section, para, text, box: "" });
      const numbers = new Map<number, number>();
      const cells = new Map<string, Paragraph[]>();
      for (const path of inside.get(`${section}:${para}`) ?? []) {
        const outer = path[0].controlIndex;
        if (!numbers.has(outer)) numbers.set(outer, boxes++);
        // Which paragraph of the outer cell one is in counts for a table in a table, not for the paragraph's own.
        const box = `${numbers.get(outer)}:${path.map((step, at) => [at ? step.controlIndex : "", step.cellIndex, at < path.length - 1 ? step.cellParaIndex : ""].join(".")).join("/")}`;
        const named = JSON.stringify(path);
        const own = { section, para, path, box, text: doc.getTextInCellByPath(section, para, named, 0, doc.getCellParagraphLengthByPath(section, para, named)) };
        const cell = cells.get(box);
        if (cell) cell.push(own);
        else cells.set(box, [own]);
      }
      for (const cell of cells.values()) {
        const said = cell.filter(({ text: words }) => words.trim());
        all.push(...(said.length ? said : cell.slice(0, 1)));
      }
    }
  }
  return all;
}

/** Words of the copy that changed: the first of an edit's are what the arrows go to. */
type Spot = Place & { from: number; to: number };

/** Puts the changes in the copy, from the last to the first, so that the places of those before stay as they were; answers where each is. */
function putIn(doc: Written, now: Paragraph[], edits: Edit[], looks: { came: string; gone: string }): Spot[] {
  const spots: Spot[] = [];
  const write = ({ section, para, path }: Place, at: number, text: string) =>
    path ? doc.insertTextInCellByPath(section, para, JSON.stringify(path), at, text) : doc.insertText(section, para, at, text);
  const dress = ({ section, para, path }: Place, from: number, to: number, look: string) =>
    path ? doc.applyCharFormatInCellByPath(section, para, JSON.stringify(path), from, to, look) : doc.applyCharFormat(section, para, from, to, look);
  /** A paragraph of its own beside another, before it or after: those put in already move on with what they stand by. */
  const beside = ({ section, para, path }: Place, after: boolean): Place => {
    const last = path?.at(-1);
    const next = (last?.cellParaIndex ?? para) + (after ? 1 : 0);
    if (path && last) {
      const named = JSON.stringify(path);
      doc.splitParagraphInCellByPath(section, para, named, after ? doc.getCellParagraphLengthByPath(section, para, named) : 0);
      const cell = JSON.stringify([...path.slice(0, -1), { ...last, cellParaIndex: -1 }]);
      for (const spot of spots) {
        const own = spot.path?.at(-1);
        if (!own || spot.section !== section || spot.para !== para || own.cellParaIndex < next) continue;
        if (JSON.stringify([...spot.path!.slice(0, -1), { ...own, cellParaIndex: -1 }]) === cell) own.cellParaIndex++;
      }
      return { section, para, path: [...path.slice(0, -1), { ...last, cellParaIndex: next }] };
    }
    // Split at its start, a paragraph would leave a table or a picture standing there to the one put in; the first of the text keeps its section's own.
    if (!after && para > 0 && doc.getControlTextPositions(section, para) !== "[]") doc.insertParagraph(section, para);
    else doc.splitParagraph(section, para, after ? doc.getParagraphLength(section, para) : 0);
    for (const spot of spots) if (spot.section === section && spot.para >= next) spot.para++;
    return { section, para: next };
  };
  // A control in what was taken out is not a word of it.
  const plain = (text: string) => text.replace(/[\u0000-\u0008\u000b-\u001f\ufffc]/gu, "");
  for (const edit of [...edits].reverse()) {
    const by = now[Math.min(edit.to, now.length - 1)] ?? { section: 0, para: 0, text: "", box: "" };
    let place: Place = { section: by.section, para: by.para, path: by.path?.map((step) => ({ ...step })) };
    if (edit.gone) {
      const text = plain(edit.pieces[0].text);
      // One gone of the text, or of a cell no longer there, by a cell of a table goes by the table instead.
      if (by.path && edit.box !== by.box) place = { section: by.section, para: by.para };
      place = beside(place, Boolean(edit.after) || edit.to >= now.length);
      write(place, 0, text);
      dress(place, 0, count(text), looks.gone);
      spots.push({ ...place, from: 0, to: count(text) });
      continue;
    }
    // Its pieces from the last to the first as well: the offset is where a piece starts among the version's own words.
    let at = count(by.text);
    let first: [number, number] = [0, 0];
    for (const { how, text } of [...edit.pieces].reverse()) {
      if (how === "removed") {
        const words = plain(text);
        write(place, at, words);
        dress(place, at, at + count(words), looks.gone);
        first = [at, at + count(words)];
        continue;
      }
      at -= count(text);
      if (how === "same") continue;
      dress(place, at, at + count(text), looks.came);
      first = [at, at + count(text)];
    }
    spots.push({ ...place, from: first[0], to: first[1] });
  }
  return spots.reverse();
}

/** A colour the page names, as rhwp is told one, whole or as a tint of it on the paper. */
function hexOf(root: HTMLElement, colour: string, strength = 1): string {
  const probe = Object.assign(document.createElement("span"), { hidden: true });
  probe.style.color = colour;
  root.append(probe);
  const parts = getComputedStyle(probe).color.match(/[\d.]+/gu)?.slice(0, 3).map(Number) ?? [0, 0, 0];
  probe.remove();
  return `#${parts.map((part) => Math.round(255 - (255 - part) * strength).toString(16).padStart(2, "0")).join("")}`;
}

/** Marks what changed in a Hangul file's version, whose pages are drawn in `now.into`. */
export async function inHangul(base: string, now: Version, before: Uint8Array): Promise<Shown> {
  await breath();
  const old = (await hangulFile(base, before)) as Written;
  const was = await paragraphsOf(old);
  old.free();
  await breath();
  const doc = (await hangulFile(base, now.bytes)) as Written;
  const own = await paragraphsOf(doc);
  const edits = editsOf(was.map(({ text }) => text), own.map(({ text }) => text), { before: was.map(({ box }) => box), now: own.map(({ box }) => box) });
  if (!edits.length) return { count: 0, go: () => undefined };
  const colour = hexOf(now.into, "var(--edit-by, var(--accent))");
  const looks = {
    came: JSON.stringify({ textColor: colour, shadeColor: hexOf(now.into, "var(--edit-by, var(--accent))", 0.14) }),
    // What was taken out takes the look of the words it is put beside: white is no tint.
    gone: JSON.stringify({ textColor: colour, shadeColor: "#ffffff", strikethrough: true, strikeColor: colour }), // check-colors: data — rhwp's word for none
  };
  await breath();
  doc.beginBatch();
  let spots: Spot[];
  try {
    spots = putIn(doc, own, edits, looks);
  } finally {
    doc.endBatch();
  }
  const sizeOf = (page: number) => JSON.parse(doc.getPageInfo(page)) as { width: number; height: number };
  const [marked, plain] = ["edit-marked", "edit-plain"].map((className) => Object.assign(document.createElement("div"), { className }));
  plain.append(...now.into.childNodes);
  now.into.append(marked, plain);
  // What was taken out shows here too, of the version it was in.
  holdBack(now.into, now.bytes, before);
  const drawn = drawPages(doc, marked);
  // Each page as tall as it will be once it is drawn: what the arrows go to stays where it was while those before it are.
  marked.querySelectorAll<HTMLElement>(".hwp-page").forEach((page, at) => {
    const { width, height } = sizeOf(at);
    page.style.aspectRatio = `${width} / ${height}`;
  });
  /** The boxes round the words the arrows came to, a line's each. */
  let round: HTMLElement[] = [];
  const go = (at: number) => {
    for (const one of round) one.remove();
    const { section, para, path, from, to } = spots[at];
    const named = path && JSON.stringify(path);
    const { pageIndex } = JSON.parse(named ? doc.getCursorRectByPath(section, para, named, from) : doc.getCursorRect(section, para, from)) as Rect;
    const page = drawn.page(pageIndex);
    const { width, height } = sizeOf(pageIndex);
    const runs = (JSON.parse(doc.getPageTextLayout(pageIndex)) as { runs: Run[] }).runs.filter((run) => run.secIdx === section
      && (named ? run.parentParaIdx === para && JSON.stringify(run.cellPath) === named : run.parentParaIdx === undefined && run.paraIdx === para));
    round = runs.flatMap((run) => {
      const [start, end] = [Math.max(from, run.charStart), Math.min(to, run.charStart + run.charX.length - 1)].map((letter) => run.charX[letter - run.charStart]);
      if (!(end > start)) return [];
      const box = Object.assign(document.createElement("div"), { className: "edit-here" });
      Object.assign(box.style, { left: `${((run.x + start) / width) * 100}%`, top: `${(run.y / height) * 100}%`, width: `${((end - start) / width) * 100}%`, height: `${(run.h / height) * 100}%` });
      return [box];
    });
    page.append(...round);
    (round[0] ?? page).scrollIntoView({ block: "center", behavior: "smooth" });
  };
  return { count: edits.length, go, drawAll: drawn.all };
}
