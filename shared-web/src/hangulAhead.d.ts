import type { Pressed, Taken } from "./keptKeys";
/** Tells `press` each place pressed on a page drawn in `root`: the page, and how far across and down it in its own size; beside them, none told. */
export function watchPages(root: HTMLElement, press: (place: object | null) => void): () => void;
/** Whether nothing is written in the document the studio has: one page, with nothing drawn on its paper. */
export function blankHangul(studio: { pageCount: () => Promise<number>; getPageSvg: (page: number) => Promise<string> }): Promise<boolean>;
/**
 * Gives the studio the keyboard, and writes in it what was kept, each word at the place pressed before it. `root` has the
 * pages drawn meanwhile, standing where the studio's do. `onePlace` says whether nothing is in the document, where a press
 * before its pages were drawn could be for its start alone; `stands` answers once the page's menus are there, before which
 * no shortcut is given it nor the keys let go of.
 */
export function studioTakes(frame: HTMLIFrameElement, root: HTMLElement, onePlace: () => Promise<boolean>, stands?: () => Promise<void>):
  (kept: Pressed[], rests?: () => Promise<void>) => Promise<Taken>;
