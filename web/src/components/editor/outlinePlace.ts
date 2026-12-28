import { useLayoutEffect, useState, type RefObject } from "react";
import { followScreenKind, touchScreen } from "@/lib/screenKind";
import { appReadsFromRight } from "@/lib/textDirection";
import { watchPageSize } from "../page/pageSizeWatch";
import { outlineScope } from "./outlineFollow";

// The outline's marks take 56px from the scroll area's far edge; it needs
// a little air beside the text too.
const OUTLINE_ROOM = 64;
/** How far under the top of the page's scroll area the first mark stays once the page is scrolled past it. */
export const FIRST_MARK_UNDER_TOP = 130;
/** How far over the middle of the title's line the first mark stands at the page's top. */
const FIRST_MARK_OVER_TITLE = 7;

/**
 * Where the floating outline stands in its page: `start`, how far under the
 * head of the page's document its first mark is — beside the page's title,
 * 7px over the middle of its line, a cover or an icon over the title or not —
 * and whether the page has room for it. It goes up with the title as the page
 * scrolls and stays once 130px under the top of the scroll area
 * (FloatingPageOutline.module.css .stand), in a page and in a center peek's
 * window alike.
 *
 * It floats only in the room past the text, so none on a narrow screen
 * (at 390px it lay over the text's end) nor in a side peek (a 720 side
 * peek's page with headings), and only for a pointer: a touch screen shows
 * none at any width (at 834 and 1210 alike, where a window with a mouse
 * shows it at 1194 and 1440).
 */
export function useOutlinePlace(place: RefObject<HTMLElement | null>, placed: boolean) {
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  const [stands, setStands] = useState({ start: 0, visible: false });
  useLayoutEffect(() => {
    const scope = outlineScope(place), into = scope?.querySelector<HTMLElement>(":scope > [data-page-outline-slot]") ?? null;
    setSlot(into);
    if (!scope || !into || place.current?.closest('[data-row-page-mode="side"]')) { setStands((current) => ({ ...current, visible: false })); return; }
    if (!placed) return;
    const measure = () => {
      const area = scope.getBoundingClientRect(), text = scope.querySelector<HTMLElement>("[data-block-id]")?.getBoundingClientRect();
      // Until a block is drawn there is no text to measure the room by, nor
      // with the page's body kept unseen (a row page's layout tab of a
      // database open in its place).
      const room = !text?.width ? 0 : appReadsFromRight() ? text.left - area.left : area.right - text.right;
      // An area scaled as it opens (a center peek grows from 98%) reads in its own pixels.
      const next = { start: titleStart(into, area.width / scope.offsetWidth || 1), visible: area.width > 0 && room >= OUTLINE_ROOM && !touchScreen() };
      setStands((current) => current.start === next.start && current.visible === next.visible ? current : next);
    };
    // The blocks are often drawn after the first measure (a page opening,
    // changing or growing), which leaves the scroll area's size as it was, so
    // the text beside the outline is watched too (2026-11-01: a page measured
    // empty kept its outline over a phone's text), and the page's head, whose
    // title an icon or another line moves. It measures with the
    // page's other size measures, before any of them writes (pageSizeWatch):
    // with an observer of its own it read the page after their writes and
    // laid it out again, 57 ms as a row's side peek opened beside a page of
    // three tables.
    measure();
    const watched = [scope, place.current?.parentElement, pageHead(into)?.head];
    const stops = [...watched.flatMap((element) => element ? [watchPageSize(element, measure)] : []), followScreenKind(measure)];
    window.addEventListener("resize", measure);
    return () => { for (const stop of stops) stop(); window.removeEventListener("resize", measure); };
  }, [place, placed]);
  return { slot, ...stands };
}

/** The page's title in the document after the outline's slot, and the head of it holding the title. */
function pageHead(slot: HTMLElement) {
  const page = slot.nextElementSibling, title = page?.querySelector<HTMLElement>("h1");
  if (!(page instanceof HTMLElement) || !title) return null;
  let head: HTMLElement = title;
  while (head.parentElement && head.parentElement !== page) head = head.parentElement;
  return { page, title, head };
}

/** How far under the outline's own place its first mark stands: beside the title's first line, in the page's pixels. */
function titleStart(slot: HTMLElement, scale: number) {
  const at = pageHead(slot);
  if (!at) return 0;
  // A page moved up under its trash banner starts over the outline's place.
  const top = at.page.getBoundingClientRect().top - (parseFloat(getComputedStyle(at.page).marginTop) || 0) * scale;
  // The line is the title's words', drawn in the heading or in a box of their own in it.
  const line = Math.max(...[at.title, at.title.firstElementChild].map((words) => words ? parseFloat(getComputedStyle(words).lineHeight) || 0 : 0));
  const title = at.title.getBoundingClientRect(), height = title.height / scale;
  const middle = (title.top - top) / scale + Math.min(height, line || height) / 2;
  return Math.max(0, Math.round((middle - FIRST_MARK_OVER_TITLE) * 10) / 10);
}
