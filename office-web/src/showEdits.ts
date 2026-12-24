// What changed in a version against the one before it, marked on the version
// as the history draws it (read.ts): words put in over their author's
// colour, words taken out struck through where they were, and a workbook's
// changed cells filled, each telling what it held, between them the rows
// nothing changed in folded into a line that counts them. The light view draws
// slides and cells as they come near, so those are marked as they are drawn;
// a Hangul file's pages are drawn again with the marks (hangulEdits.ts).
import { cellValues } from "./cellValues";
import { editsOf, type Edit } from "./edits";
import { t } from "./i18n";
import { inHangul } from "./hangulEdits";
import { readInLight } from "./read";
import "./show-edits.css";
import { entriesOf, partOf } from "./zip";

export type Shown = {
  /** How many places changed. */
  count: number;
  /** Brings one of them into view, as the arrows beside the count do. */
  go: (at: number) => void;
  /** A workbook's: draws the rows nothing changed in, or folds them. */
  rows?: (all: boolean) => Promise<void>;
  /** A Hangul file's: draws every page with its marks, to print them. */
  drawAll?: () => void;
};

export type Version = { bytes: Uint8Array; into: HTMLElement; sheets: HTMLElement };

/**
 * Marks what changed. A file's first version has none before it: a workbook's counts each sheet's cells as put in at once,
 * and marks none; another's is null.
 */
export async function showEdits(kind: string, base: string, name: string, language: string, now: Version, before: Uint8Array | null): Promise<Shown | null> {
  if (kind === "xlsx") return inWorkbook(now, before);
  if (!before) return null;
  if (kind === "docx") return inDocument(base, name, language, now, before);
  if (kind === "pptx") return inSlides(now, before);
  return inHangul(base, now, before);
}

/** Wraps a paragraph's words that came in marks, and puts those that went where they were. */
function mark(paragraph: HTMLElement, edit: Edit): HTMLElement | null {
  const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT);
  const texts: Text[] = [];
  while (walker.nextNode()) texts.push(walker.currentNode as Text);
  let at = 0;
  let within = 0;
  let first: HTMLElement | null = null;
  const marked = (how: string, text: string) => {
    const span = Object.assign(document.createElement("span"), { className: `edit-${how}`, textContent: text });
    first ??= span;
    return span;
  };
  for (const { how, text } of edit.pieces) {
    if (how === "removed") {
      const gone = marked("removed", text);
      const here = texts[at];
      if (!here) paragraph.append(gone);
      else if (within === 0) here.before(gone);
      else {
        const rest = here.splitText(within);
        texts.splice(at + 1, 0, rest);
        rest.before(gone);
        at++;
        within = 0;
      }
      continue;
    }
    for (let left = text.length; left > 0 && texts[at];) {
      const here = texts[at];
      const take = Math.min(left, here.data.length - within);
      if (how === "added" && take > 0) {
        const part = within ? here.splitText(within) : here;
        const rest = part.data.length > take ? part.splitText(take) : null;
        const span = marked("added", "");
        part.before(span);
        span.append(part);
        texts.splice(at, 1, ...(within ? [here] : []), part, ...(rest ? [rest] : []));
        at += within ? 2 : 1;
        within = 0;
      } else if (within + take < here.data.length) within += take;
      else (at++, (within = 0));
      left -= take;
    }
  }
  return first;
}

const goTo = (places: () => (HTMLElement | null)[]) => (at: number) => {
  const all = places();
  for (const place of all) place?.classList.remove("edit-here");
  all[at]?.classList.add("edit-here");
  all[at]?.scrollIntoView({ block: "center", behavior: "smooth" });
};

/** What the light view answers of a document it drew: `whole` has its paragraphs as the file has them while something reads them, where a page ends in one. */
type WordRead = { wordRead?: { whole: <Done>(run: () => Done) => Done } };
const whole = <Done>(root: HTMLElement & WordRead, run: () => Done): Done => (root.wordRead ? root.wordRead.whole(run) : run());

/** A Word file: both versions drawn, paragraph against paragraph. */
async function inDocument(base: string, name: string, language: string, now: Version, before: Uint8Array): Promise<Shown> {
  const older = document.createElement("main");
  older.className = "light edit-unseen";
  now.into.after(older);
  let was: { old: string[]; oldBoxes: string[] };
  try {
    await readInLight(base, "docx", before, name, language, older, document.createElement("nav"));
    was = whole(older, () => {
      const all = paragraphs(older);
      return { old: all.map((one) => one.textContent ?? ""), oldBoxes: boxesOf(older, all) };
    });
  } finally {
    older.remove();
  }
  const places = whole(now.into, () => markedIn(now.into, was));
  return { count: places.length, go: goTo(() => places) };
}

/** Marks in a document drawn what it has another way than the one before it. */
function markedIn(into: HTMLElement, { old, oldBoxes }: { old: string[]; oldBoxes: string[] }): (HTMLElement | null)[] {
  const here = paragraphs(into);
  const boxes = boxesOf(into, here);
  const places: (HTMLElement | null)[] = [];
  for (const edit of editsOf(old, here.map((one) => one.textContent ?? ""), { before: oldBoxes, now: boxes })) {
    const beside = here[edit.to];
    if (!edit.gone) places.push(beside ? mark(beside, edit) : null);
    else {
      // One gone of the body, or of a cell no longer there, by a cell of a table goes by the table instead.
      const table = beside && edit.box !== boxes[edit.to] ? outermostTable(beside) : null;
      const by = table ?? beside;
      const gone = document.createElement("p");
      gone.className = (table ? here.find((one) => !one.closest("td, th")) : beside)?.className ?? here.at(-1)?.className ?? "";
      gone.append(Object.assign(document.createElement("span"), { className: "edit-removed", textContent: edit.pieces[0].text }));
      if (by && edit.after) by.after(gone);
      else if (by) by.before(gone);
      else here.at(-1)?.after(gone);
      places.push(gone);
    }
  }
  return places;
}

/** A document's paragraphs with words, and a table's cell with none by its first: what was in a cell emptied is told in it. */
const paragraphs = (root: HTMLElement) => [...root.querySelectorAll<HTMLElement>("section.docx p")].filter((one) => {
  const cell = one.closest("td, th");
  return Boolean(one.textContent?.trim()) || (cell !== null && !cell.textContent?.trim() && cell.querySelector("p") === one);
});

/** The table a paragraph is in that no other table holds. */
function outermostTable(paragraph: HTMLElement): HTMLElement | null {
  let table = paragraph.closest("table");
  for (let outer = table?.parentElement?.closest("table"); outer; outer = outer.parentElement?.closest("table")) table = outer;
  return table;
}

/** The table's cell each paragraph is in — the table's place among the document's, its row's, the cell's — or "" for the body. */
function boxesOf(root: HTMLElement, all: HTMLElement[]): string[] {
  const tables = [...root.querySelectorAll("section.docx table")];
  return all.map((one) => {
    const cell = one.closest<HTMLTableCellElement>("td, th");
    const row = cell?.parentElement;
    return cell && row instanceof HTMLTableRowElement ? `${tables.indexOf(cell.closest("table")!)}:${row.rowIndex}:${cell.cellIndex}` : "";
  });
}

/** The words of a presentation's slides, by paragraph, each with the box it is in: its table's cell, or its shape. */
async function slideTexts(bytes: Uint8Array): Promise<{ slide: number; text: string; box: string }[]> {
  const entries = new Map((entriesOf(bytes) ?? []).map((entry) => [entry.name, entry]));
  const part = async (path: string) => {
    const entry = entries.get(path);
    return new DOMParser().parseFromString(entry ? new TextDecoder().decode(await partOf(bytes, entry)) : "<none/>", "application/xml");
  };
  const every = (within: Document | Element, tag: string) => [...within.getElementsByTagNameNS("*", tag)];
  const targets = new Map(every(await part("ppt/_rels/presentation.xml.rels"), "Relationship").map((one) => [one.getAttribute("Id"), one.getAttribute("Target") ?? ""]));
  const out: { slide: number; text: string; box: string }[] = [];
  let slide = 0;
  for (const one of every(await part("ppt/presentation.xml"), "sldId")) {
    const target = targets.get(one.getAttributeNS("http://schemas.openxmlformats.org/officeDocument/2006/relationships", "id")) ?? "";
    const path = target.startsWith("/") ? target.slice(1) : `ppt/${target}`;
    const shown = await part(path);
    const boxes = { tc: every(shown, "tc"), sp: every(shown, "sp") };
    for (const paragraph of every(shown, "p")) {
      const text = every(paragraph, "t").map((run) => run.textContent ?? "").join("");
      if (!text.trim()) continue;
      let box = `${slide}`;
      for (let up = paragraph.parentElement; up; up = up.parentElement) {
        if (up.localName !== "tc" && up.localName !== "sp") continue;
        box = `${slide}:${up.localName}:${boxes[up.localName].indexOf(up)}`;
        break;
      }
      out.push({ slide, text, box });
    }
    slide++;
  }
  return out;
}

/** The innermost element around each text of a slide that holds all of a paragraph's. */
function paragraphOf(slide: HTMLElement, text: string): HTMLElement | null {
  const plain = (words: string | null) => (words ?? "").replace(/\s+/gu, " ").trim();
  const wanted = plain(text);
  const around = [...slide.querySelectorAll<HTMLElement>("*")].filter((one) => !one.querySelector(".edit-added, .edit-removed") && plain(one.textContent) === wanted);
  return around.at(-1) ?? null;
}

/** A presentation: the slides' words from the files, marked on each slide as it is drawn. */
async function inSlides(now: Version, before: Uint8Array): Promise<Shown> {
  const [old, next] = await Promise.all([slideTexts(before), slideTexts(now.bytes)]);
  const edits = editsOf(old.map(({ text }) => text), next.map(({ text }) => text), { before: old.map(({ box }) => box), now: next.map(({ box }) => box) })
    .map((edit) => ({ edit, slide: next[Math.min(edit.to, next.length - 1)]?.slide ?? 0, place: null as HTMLElement | null }));
  const dress = () => {
    for (const one of edits) {
      if (one.place?.isConnected) continue;
      const slide = now.into.querySelector<HTMLElement>(`[data-slide-index="${one.slide}"]`);
      if (!slide) continue;
      const { edit } = one;
      const found = edit.gone ? null : paragraphOf(slide, next[edit.to].text);
      if (found) one.place = mark(found, { ...edit, pieces: edit.pieces });
    }
  };
  let planned = 0;
  new MutationObserver(() => {
    window.clearTimeout(planned);
    planned = window.setTimeout(dress, 120);
  }).observe(now.into, { childList: true, subtree: true });
  dress();
  const slideOf = (at: number) => now.into.querySelector<HTMLElement>(`[data-slide-index="${edits[at].slide}"]`);
  return { count: edits.length, go: goTo(() => edits.map(({ place }, at) => (place?.isConnected ? place : slideOf(at)))) };
}

/** What the light view answers of a workbook it drew (light-sheet.js): a cell drawn however far it is, and its sheets folded to some of their rows. */
type SheetRead = {
  sheetRead?: { reach?: (row: number, column: number) => HTMLElement | null; cell?: (row: number, column: number) => HTMLElement | null };
  bookRead?: { fold?: (kept: Map<string, number[]> | null, words: (count: number) => string) => Promise<void> };
};

/** Cells changed together: from one to another, rows and columns from zero. */
export type Block = { top: number; left: number; bottom: number; right: number };

/**
 * The cells changed, counted a block each: those side by side in a row, and with them the same columns of the rows
 * right under it; by their first rows and columns.
 */
export function blocksOf(cells: Iterable<string>): Block[] {
  const rows = new Map<number, number[]>();
  for (const at of cells) {
    const [row, column] = at.split(",").map(Number);
    const columns = rows.get(row);
    if (columns) columns.push(column);
    else rows.set(row, [column]);
  }
  const blocks: Block[] = [];
  // The blocks the row before ended with, by their columns.
  let above = new Map<string, Block>();
  for (const [row, columns] of [...rows].sort((one, other) => one[0] - other[0])) {
    const here = new Map<string, Block>();
    columns.sort((one, other) => one - other);
    for (let from = 0, to = 0; from < columns.length; from = to) {
      for (to = from + 1; to < columns.length && columns[to] === columns[to - 1] + 1; to++);
      const [left, right] = [columns[from], columns[to - 1]];
      let block = above.get(`${left}:${right}`);
      if (block?.bottom === row - 1) block.bottom = row;
      else blocks.push((block = { top: row, left, bottom: row, right }));
      here.set(`${left}:${right}`, block);
    }
    above = here;
  }
  return blocks.sort((one, other) => one.top - other.top || one.left - other.left);
}

/** A workbook: cell against cell of the sheets of the same name, marked as they are drawn. */
async function inWorkbook(now: Version, before: Uint8Array | null): Promise<Shown | null> {
  const hidden = new Map<string, Set<number>>();
  const [old, next] = await Promise.all([before && cellValues(before), cellValues(now.bytes, hidden)]);
  const root = now.into as HTMLElement & SheetRead;
  const grid = root.querySelector<HTMLElement>(".grid");
  if (!grid) return null;
  const changed = new Map<string, Map<string, string>>();
  const blocks: (Block & { name: string })[] = [];
  const kept = new Map<string, number[]>();
  // A sheet hidden in the file has no tab, and isn't read here.
  const tabs = new Set([...now.sheets.querySelectorAll('[role="tab"]')].map((tab) => tab.textContent ?? ""));
  for (const [name, cells] of next) {
    if (tabs.size && !tabs.has(name)) continue;
    if (!old) {
      const used = { name, top: 0, left: 0, bottom: -1, right: -1 };
      for (const at of cells.keys()) {
        const [row, column] = at.split(",").map(Number);
        used.bottom = Math.max(used.bottom, row);
        used.right = Math.max(used.right, column);
      }
      if (used.bottom < 0) continue;
      blocks.push(used);
      kept.set(name, Array.from({ length: used.bottom + 1 }, (_, row) => row));
      continue;
    }
    const held = old.get(name) ?? new Map<string, string>();
    const of = new Map<string, string>();
    for (const [at, value] of cells) if ((held.get(at) ?? "") !== value) of.set(at, held.get(at) ?? "");
    for (const [at, value] of held) if (!cells.has(at)) of.set(at, value);
    // What changed in a row hidden in the version is neither shown nor counted.
    const unseen = hidden.get(name);
    if (unseen?.size) for (const at of of.keys()) if (unseen.has(Number(at.split(",")[0]))) of.delete(at);
    if (!of.size) continue;
    changed.set(name, of);
    const own = blocksOf(of.keys());
    blocks.push(...own.map((block) => ({ name, ...block })));
    kept.set(name, own.flatMap(({ top, bottom }) => Array.from({ length: bottom - top + 1 }, (_, row) => top + row)));
  }
  root.toggleAttribute("data-first", !old);
  const shownName = () => now.sheets.querySelector('[role="tab"][aria-selected="true"]')?.textContent ?? "";
  // A sheet nothing changed in has no row to show where those are folded: it says so in its grid's place.
  const none = Object.assign(document.createElement("p"), { className: "edit-none", textContent: t("versions.sheetUnchanged"), hidden: true });
  grid.after(none);
  let folded = false;
  // The block the arrows came to, its edge drawn round all of it, on the cells drawn by now.
  let at: (Block & { name: string }) | null = null;
  const edges = ["edit-here", "edit-top", "edit-bottom", "edit-start", "edit-end"];
  const outline = () => {
    for (const cell of grid.querySelectorAll(".edit-here")) cell.classList.remove(...edges);
    if (!at || at.name !== shownName()) return;
    const { top, left, bottom, right } = at;
    const edge = (row: number, column: number, side: string) => root.sheetRead?.cell?.(row, column)?.classList.add("edit-here", side);
    for (let column = left; column <= right; column++) (edge(top, column, "edit-top"), edge(bottom, column, "edit-bottom"));
    for (let row = top; row <= bottom; row++) (edge(row, left, "edit-start"), edge(row, right, "edit-end"));
  };
  const dress = () => {
    const of = changed.get(shownName());
    none.hidden = !folded || kept.has(shownName());
    grid.hidden = !none.hidden;
    for (const cell of grid.querySelectorAll<HTMLElement>("td[data-r]")) {
      const was = of?.get(`${cell.dataset.r},${cell.dataset.c}`);
      cell.classList.toggle("edit-cell", was !== undefined);
      if (was !== undefined) cell.title = was;
    }
    outline();
  };
  let planned = 0;
  new MutationObserver(() => {
    window.cancelAnimationFrame(planned);
    planned = window.requestAnimationFrame(dress);
  }).observe(grid, { childList: true, subtree: true });
  dress();
  return {
    count: blocks.length,
    go(index) {
      at = blocks[index];
      const { name, top, left } = at;
      if (shownName() !== name) [...now.sheets.querySelectorAll<HTMLElement>('[role="tab"]')].find((one) => one.textContent === name)?.click();
      // The grid draws its rows as they come near: one further is drawn first.
      const cell = root.sheetRead?.reach?.(top, left);
      dress();
      cell?.scrollIntoView({ block: "center", inline: "center" });
    },
    // A package from before the Office Editor 1.0.88 folds none: every row is drawn, as it was.
    ...(root.bookRead?.fold && {
      async rows(all: boolean) {
        folded = !all;
        await root.bookRead!.fold!(folded ? kept : null, (count) => t("versions.rowsUnchanged", { count }));
        dress();
      },
    }),
  };
}
