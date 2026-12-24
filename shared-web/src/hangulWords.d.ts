/** A file rhwp has open, as far as drawing a page of it to read goes. */
export type HangulPages = {
  renderPageToCanvas: (page: number, canvas: HTMLCanvasElement, scale: number) => void;
  /** A page's runs of text as rhwp lays it out, as JSON. */
  getPageTextLayout?: (page: number) => string;
};
/** A run of a page's text as rhwp lays it out: where it is, in the page's own pixels, and how it is set. */
type Run = { x: number; y: number; w: number; h: number; fontFamily?: string; fontSize?: number; bold?: boolean; italic?: boolean };
/** A page's words as they read: each run that has any, and what parts it from the one before (a line's end, a gap). */
export type Read = { letters: string; before: string; run: Run }[];
/** What a page of an open file reads. */
export function readPage(doc: HangulPages, at: number): Read;
/** A page's words as one text: what a page not drawn yet holds meanwhile, the same as its words once drawn. */
export function textOf(read: Read): string;
/** Draws a page of an open file in its place, on a canvas, its words over it to pick, copy and find, `words`, its SVG, over them for its links. */
export function drawPage(doc: HangulPages, at: number, page: HTMLElement, words: SVGSVGElement, read?: () => Read, widest?: number): void;
