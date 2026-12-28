// Where a comment stands in a file, for the screens that show it beside one: the
// drive's preview and the office's file read. Kept in the comment's anchor as the
// Drive API describes anchors: the version it was made on and its regions,
// each a part of a page (rect, of the page's width and height, with page, and
// how many pages the document was drawn with, pages), a
// run of the file's text (txt: where it starts and how long it is) or a
// moment of a film (time: its seconds from the start). letters is never kept:
// where the comment's words are in the version shown, of a comment on another
// (commentWords.ts), as so many letters of a page's, or of the one text's.
export type Region = {
  page?: number; pages?: number; rect?: { x: number; y: number; w: number; h: number }; text?: { start: number; length: number }; time?: number;
  letters?: { start: number; length: number; of: number };
};
/** A part of the shown document, in its own pixels. */
export type Box = { left: number; top: number; width: number; height: number };

type Written = {
  a?: { page?: { p?: number; mp?: number }; rect?: { x?: number; y?: number; w?: number; h?: number; mw?: number; mh?: number }; txt?: { o?: number; l?: number }; time?: { t?: number } }[];
};

/** As much of the words a comment is made on as is kept with it. */
export const QUOTED_MOST = 2000;

export function readAnchor(anchor: string | undefined): Region[] {
  if (!anchor) return [];
  let written: Written;
  try {
    written = JSON.parse(anchor) as Written;
  } catch {
    return [];
  }
  if (!written || !Array.isArray(written.a)) return [];
  const regions: Region[] = [];
  for (const part of written.a) {
    const page = Number.isFinite(part?.page?.p) ? Number(part.page?.p) : undefined;
    const rect = part?.rect;
    if (rect && [rect.x, rect.y, rect.w, rect.h].every((side) => Number.isFinite(side))) {
      const across = Number(rect.mw) || 1;
      const down = Number(rect.mh) || 1;
      const pages = Number(part.page?.mp) > 0 ? Number(part.page?.mp) : undefined;
      regions.push({ page, ...(pages ? { pages } : {}), rect: { x: Number(rect.x) / across, y: Number(rect.y) / down, w: Number(rect.w) / across, h: Number(rect.h) / down } });
    } else if (part?.txt && Number.isFinite(part.txt.o) && Number.isFinite(part.txt.l)) {
      regions.push({ page, text: { start: Number(part.txt.o), length: Number(part.txt.l) } });
    } else if (Number.isFinite(part?.time?.t) && Number(part.time?.t) >= 0) {
      regions.push({ time: Number(part.time?.t) });
    }
  }
  return regions;
}

const fine = (value: number) => Math.round(value * 1e5) / 1e5;

export function writeAnchor(regions: Region[], revision: string | undefined, pages: number): string {
  return JSON.stringify({
    r: revision ?? "head",
    a: regions.map((region) => ({
      ...(region.page === undefined ? {} : { page: { p: region.page, mp: Math.max(pages, 1) } }),
      ...(region.rect ? { rect: { x: fine(region.rect.x), y: fine(region.rect.y), w: fine(region.rect.w), h: fine(region.rect.h), mw: 1, mh: 1 } } : {}),
      ...(region.text ? { txt: { o: region.text.start, l: region.text.length } } : {}),
      ...(region.time === undefined ? {} : { time: { t: fine(region.time) } }),
    })),
  });
}

/** The part a comment is begun on, with its words and the version it was picked in. */
export type Picked = { regions: Region[]; words?: string; version?: string };

/** What a comment on it is sent with. */
export function commentBody(picked: Picked, text: string, pages: number) {
  return {
    content: text,
    ...(picked.regions.length ? { anchor: writeAnchor(picked.regions, picked.version, pages) } : {}),
    ...(picked.words ? { quotedFileContent: { mimeType: "text/plain", value: picked.words.slice(0, QUOTED_MOST) } } : {}),
  };
}

/** What each kind's drawing to read calls a page: Word's, Hangul's, PowerPoint's. */
const PAGES = "section.docx, .hwp-page, [data-slide-index]";

/** Numbers the pages of a file drawn to read, from 0 as anchors do, and answers them. */
export function numberPages(drawing: HTMLElement): HTMLElement[] {
  const pages = [...drawing.querySelectorAll<HTMLElement>(PAGES)].filter((page) => !page.parentElement?.closest(PAGES));
  pages.forEach((page, index) => (page.dataset.page = page.dataset.slideIndex ?? String(index)));
  return pages;
}

/** The document's pages, in order: what is marked with data-page. */
export const pagesOf = (doc: HTMLElement): HTMLElement[] =>
  [...doc.querySelectorAll<HTMLElement>("[data-page]")].sort((a, b) => Number(a.dataset.page) - Number(b.dataset.page));

/** The one text a document is, where it isn't pages. */
export const textOf = (doc: HTMLElement) => doc.querySelector<HTMLElement>("[data-text]");

/** Every text node under a part, in order, with where its text starts. */
export function textNodes(root: Node): { node: Text; start: number }[] {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const found: { node: Text; start: number }[] = [];
  let start = 0;
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    found.push({ node: node as Text, start });
    start += (node as Text).length;
  }
  return found;
}

/** A run of a part's text as a range of the document. */
export function rangeAt(root: Node, start: number, length: number, nodes = textNodes(root)): Range | null {
  const place = (at: number, end: boolean) => {
    const holder = nodes.find(({ node, start }) => (end ? at > start : at >= start) && at <= start + node.length && (end || at < start + node.length || node.length === 0));
    return holder ? ([holder.node, at - holder.start] as const) : null;
  };
  const from = place(start, false);
  const to = place(start + length, true);
  if (!from || !to) return null;
  const range = document.createRange();
  range.setStart(...from);
  range.setEnd(...to);
  return range;
}

/** A run of a part's letters as a range of the document, its spaces and line ends not counted. */
function rangeOfLetters(root: Node, start: number, length: number): Range | null {
  const range = document.createRange();
  let before = 0;
  for (const { node } of textNodes(root)) {
    // One of the two halves a picture letter is written in counts as a letter, as commentWords.ts counts them.
    for (const { index } of node.data.matchAll(/\S/g)) {
      if (before === start) range.setStart(node, index);
      before += 1;
      if (before === start + length) return range.setEnd(node, index + 1), range;
    }
  }
  return null;
}

/** Whether two runs of text that follow each other stand apart: in blocks of their own, on lines of their own, or with room between them. */
export function standApart(before: Text, after: Text): boolean {
  const blockOf = (node: Text) => {
    let part = node.parentElement;
    while (part && getComputedStyle(part).display.startsWith("inline")) part = part.parentElement;
    return part;
  };
  if (blockOf(before) !== blockOf(after)) return true;
  const letter = (node: Text, at: number) => {
    const range = document.createRange();
    range.setStart(node, at);
    range.setEnd(node, at + 1);
    return range.getBoundingClientRect();
  };
  const last = letter(before, before.data.trimEnd().length - 1), first = letter(after, after.data.search(/\S/u));
  return Math.abs(last.top - first.top) > last.height / 2 || Math.max(first.left - last.right, last.left - first.right) > last.height / 4;
}

/** Boxes of a range's lines, those on one line joined. */
function linesOf(range: Range): DOMRect[] {
  const lines: DOMRect[] = [];
  for (const rect of range.getClientRects()) {
    if (rect.width < 1 || rect.height < 1) continue;
    const last = lines[lines.length - 1];
    if (last && Math.abs(last.top - rect.top) < rect.height / 2 && rect.left <= last.right + rect.height) {
      const left = Math.min(last.left, rect.left);
      const top = Math.min(last.top, rect.top);
      lines[lines.length - 1] = new DOMRect(left, top, Math.max(last.right, rect.right) - left, Math.max(last.bottom, rect.bottom) - top);
    } else lines.push(rect);
  }
  return lines;
}

/**
 * A part of a page in a document drawn now with other pages than when it was picked — a Word file read before its pages were
 * cut where they are full was one page however long —: as far down the whole of it as it was.
 */
function placed(region: Region, pages: number): Region {
  if (!region.rect || !region.pages || !pages || region.pages === pages) return region;
  const share = pages / region.pages;
  const down = ((region.page ?? 0) + region.rect.y) * share;
  const page = Math.min(pages - 1, Math.floor(down));
  return { ...region, page, rect: { ...region.rect, y: down - page, h: Math.min(1, region.rect.h * share) } };
}

/** Where regions are in the document as it is drawn now. */
export function boxesOf(doc: HTMLElement, kept: Region[]): Box[] {
  const pages = doc.querySelectorAll("[data-page]").length;
  const regions = kept.map((region) => placed(region, pages));
  const origin = doc.getBoundingClientRect();
  const boxes: Box[] = [];
  const place = (rect: { left: number; top: number; width: number; height: number }) =>
    boxes.push({ left: rect.left - origin.left, top: rect.top - origin.top, width: rect.width, height: rect.height });
  for (const region of regions) {
    if (region.rect) {
      const page = doc.querySelector<HTMLElement>(`[data-page="${region.page ?? 0}"]`)?.getBoundingClientRect();
      if (page) {
        place({ left: page.left + region.rect.x * page.width, top: page.top + region.rect.y * page.height, width: region.rect.w * page.width, height: region.rect.h * page.height });
      }
    } else if (region.text) {
      const root = textOf(doc);
      const range = root && rangeAt(root, region.text.start, region.text.length);
      if (range) linesOf(range).forEach(place);
    } else if (region.letters) {
      const { start, length, of } = region.letters;
      const page = region.page === undefined ? null : doc.querySelector<HTMLElement>(`[data-page="${region.page}"]`);
      // A PDF's page drawn, or a page whose words are drawn with it.
      const root = page ? (page.classList.contains("pv-page") ? page.querySelector(".pv-words") : page) : textOf(doc);
      const range = root && rangeOfLetters(root, start, length), lines = range ? linesOf(range) : [];
      lines.forEach(place);
      // Not drawn yet, it is taken to be about as far down its page as its words are among the page's: nothing is marked, but there it is gone to.
      const whole = lines.length ? undefined : page?.getBoundingClientRect();
      if (whole) place({ left: whole.left, top: whole.top + (whole.height * start) / Math.max(1, of), width: whole.width, height: 0 });
    }
  }
  return boxes;
}

/** The regions a selection covers in the document, and its words. */
export function regionsOf(doc: HTMLElement, selection: Selection | null): { regions: Region[]; words: string } | null {
  if (!selection || selection.isCollapsed || !selection.rangeCount) return null;
  return regionsIn(doc, selection.getRangeAt(0), selection.toString().trim());
}

/** The same of a range kept from a selection let go of since, with the words it said. */
export function regionsIn(doc: HTMLElement, range: Range, words: string): { regions: Region[]; words: string } | null {
  if (!words || !doc.contains(range.commonAncestorContainer)) return null;
  const text = textOf(doc);
  if (text) {
    if (!text.contains(range.startContainer) || !text.contains(range.endContainer)) return null;
    const before = document.createRange();
    before.setStart(text, 0);
    before.setEnd(range.startContainer, range.startOffset);
    return { regions: [{ text: { start: before.toString().length, length: range.toString().length } }], words };
  }
  const pages = pagesOf(doc).map((page) => ({ page, box: page.getBoundingClientRect() }));
  const regions: Region[] = [];
  for (const line of linesOf(range)) {
    const on = pages.find(({ box }) => line.top + line.height / 2 >= box.top && line.top + line.height / 2 <= box.bottom);
    if (!on) continue;
    const { page, box } = on;
    regions.push({
      page: Number(page.dataset.page),
      rect: { x: (line.left - box.left) / box.width, y: (line.top - box.top) / box.height, w: line.width / box.width, h: line.height / box.height },
    });
  }
  return regions.length ? { regions, words } : null;
}

/** Which of the parts marked is under a place in the document, the least of them where they lie one in another. */
export function partUnder(marks: Iterable<[string, Box[]]>, x: number, y: number): string | null {
  const under = [...marks].flatMap(([key, boxes]) => boxes.map((box) => ({ key, size: box.width * box.height, box })))
    .filter(({ box }) => x >= box.left && x <= box.left + box.width && y >= box.top && y <= box.top + box.height);
  return under.sort((a, b) => a.size - b.size)[0]?.key ?? null;
}
