// Which way a service's screen reads. The language a person reads sets it for
// the whole page in one place (readPageIn): in Arabic, Hebrew, Persian or Urdu
// the page reads from the right, and all of its frame with it — the rail and
// the lists at the right, the panes beside a conversation at the left, a
// menu's icons before its words and its arrows after them. The styles say
// where a thing sits in the reading direction (margin-inline-start,
// inset-inline-end; web/scripts/check-logical-direction.mjs), an icon that
// points along it turns over (readingSides.css), and code that places, drags
// or steps sideways asks here rather than assuming the left. A person's own
// words read their own way, whichever way the screen does (dir="auto").
import { nameInstalledApp } from "./installedApp";
import { documentDirectionForLanguage } from "./languages";

/** Has the page read in a language: its lang, and the way it reads. */
export function readPageIn(language: string): void {
  document.documentElement.lang = language;
  document.documentElement.dir = documentDirectionForLanguage(language);
}

/** Turns a service's page to a language, and the name it is installed under. */
export function turnPage(language: string): void {
  readPageIn(language);
  nameInstalledApp(language);
}

/** Whether the screen reads from the right. */
export function readsFromRight(): boolean {
  return typeof document !== "undefined" && document.documentElement.dir === "rtl";
}

/** A step along the reading direction as a step along the screen: 1, or -1 read from the right (the styles' --inline-sign). */
export function inlineSign(): 1 | -1 {
  return readsFromRight() ? -1 : 1;
}

/**
 * How far a point is from where the screen starts to read: its own x read
 * from the left, its distance from the window's right edge read from the
 * right — and back again, for the one is the other's mirror. What is placed by
 * it is set with insetInlineStart.
 */
export function fromStart(x: number): number {
  return readsFromRight() ? window.innerWidth - x : x;
}

/** A box's two sides so measured: where it starts and where it ends as the screen reads, the start always the lesser. */
export function sidesOf(box: { left: number; right: number }): { start: number; end: number } {
  return readsFromRight() ? { start: fromStart(box.right), end: fromStart(box.left) } : { start: box.left, end: box.right };
}

/** The arrow key that goes ahead in the reading direction: into a submenu, to the next of a row. */
export function aheadKey(): "ArrowRight" | "ArrowLeft" {
  return readsFromRight() ? "ArrowLeft" : "ArrowRight";
}

/** The arrow key that goes back against it: out of a submenu, to the one before. */
export function backKey(): "ArrowRight" | "ArrowLeft" {
  return readsFromRight() ? "ArrowRight" : "ArrowLeft";
}

/** The arrow written from one thing to the next of a line, as "before → after": it points on in the reading direction. */
export function aheadArrow(): "→" | "←" {
  return readsFromRight() ? "←" : "→";
}

/** The x a box starts at as the screen reads, where a menu opened from it starts: its left, or its right read from the right. */
export function startOf(box: { left: number; right: number }): number {
  return readsFromRight() ? box.right : box.left;
}

/** The x a box ends at as the screen reads. */
export function endOf(box: { left: number; right: number }): number {
  return readsFromRight() ? box.left : box.right;
}

const RIGHT_LETTER = /[\p{Script=Hebrew}\p{Script=Arabic}\p{Script=Syriac}\p{Script=Thaana}\p{Script=Nko}\p{Script=Samaritan}\p{Script=Mandaic}\p{Script=Adlam}]/u;

/** Which way words read by their first letter, as dir="auto" finds it — for a box holding boxes that find their own, which it passes over. */
export function wayOf(words: string): "ltr" | "rtl" {
  const first = /\p{L}/u.exec(words)?.[0];
  return first && RIGHT_LETTER.test(first) ? "rtl" : "ltr";
}
