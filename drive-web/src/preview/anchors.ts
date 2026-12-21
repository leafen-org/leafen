// Where a comment stands in a file, kept in the comment's anchor as Google
// Drive's API describes anchors: the version it was made on and its regions,
// each a part of a page (rect, of the page's width and height, with page, and
// how many pages the document was drawn with, pages), a
// run of the file's text (txt: where it starts and how long it is) or a
// moment of a film (time: its seconds from the start).
export type Region = { page?: number; pages?: number; rect?: { x: number; y: number; w: number; h: number }; text?: { start: number; length: number }; time?: number };
/** A part of the shown document, in its own pixels. */
export type Box = { left: number; top: number; width: number; height: number };

type Written = {
  a?: { page?: { p?: number; mp?: number }; rect?: { x?: number; y?: number; w?: number; h?: number; mw?: number; mh?: number }; txt?: { o?: number; l?: number }; time?: { t?: number } }[];
};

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

/** The document's pages, in order: what the viewers mark with data-page. */
export const pagesOf = (doc: HTMLElement): HTMLElement[] =>
  [...doc.querySelectorAll<HTMLElement>("[data-page]")].sort((a, b) => Number(a.dataset.page) - Number(b.dataset.page));

const textOf = (doc: HTMLElement) => doc.querySelector<HTMLElement>("[data-text]");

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
    }
  }
  return boxes;
}

/** The regions a selection covers in the document, and its words. */
export function regionsOf(doc: HTMLElement, selection: Selection | null): { regions: Region[]; words: string } | null {
  if (!selection || selection.isCollapsed || !selection.rangeCount) return null;
  const range = selection.getRangeAt(0);
  const words = selection.toString().trim();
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
