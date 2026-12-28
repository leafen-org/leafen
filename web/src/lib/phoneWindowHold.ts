import { writtenFoot } from "@/lib/commentBoxInSight";
import { PHONE_TOOLS_FOOT_GAP } from "@/lib/phoneTools";
import { bringLineOver } from "@/lib/phoneLineInSight";
import { softKeyboardShown } from "@/lib/softKeyboard";

/**
 * A touch screen's window stays at the top: the page scrolls under its top bar, the
 * window never does. Its document is the screen's height and doesn't scroll
 * by itself, but with a soft keyboard up the window can be scrolled by the
 * keyboard's height, and it is, to show what lies under the keyboard: iPhone
 * Safari scrolls it to a field or a line the keyboard covers as it opens, the
 * editor (ProseMirror) after Enter by what it reckons still lies under the
 * keyboard once it has scrolled the page. The top bar then slid under the
 * status bar (in iPhone Safari: 15–107px after Enter or a tap
 * on a low line, 259px as the keyboard opened on one).
 *
 * So whenever the window has scrolled while a field in the page has focus,
 * it is put back at once, and if the caret — in a comment's box, the box with
 * its tools (commentBoxInSight.ts) — is then under the foot of what shows,
 * the page's scroll that holds the field brings it up over that foot (8px,
 * where the phone's tools stand at the lowest): it is shown in the page, the
 * top bar where it was. A row's page a phone draws whole over the page holds
 * its own page's scroll (data-page-scroll) and is held so too: its property
 * values slid the window up under the status bar, or (a number) stayed under
 * a keyboard Safari laid over them without scrolling anything (in
 * iPhone 17 Safari at 402) — so the keyboard coming
 * brings a field it covers up the same way, the window unmoved, except a
 * table cell's box and a row page value's text, number, link, email or phone
 * box, which rise over the keyboard themselves (phoneCellBoxInSight.ts).
 * A field in a layer over the page (a sheet, a window) is left as the browser
 * shows it, as what holds it doesn't scroll with the page. A page zoomed in by
 * a pinch is panned as the person moves it.
 *
 * A field low in a screen whose scroll ends under it — the app passwords' name
 * at the foot of 앱, its scroll already at its end — had no scroll left to come
 * up by and stayed under the keyboard, what was typed unseen (in
 * iPhone 17 Safari at 402: the field at 624–654, what shows 384 high). While
 * a keyboard is up such a scroll takes room at its foot, as much as its field
 * lacks, and lets it go as the keyboard goes: the window stays put as before,
 * and the screen's foot comes up over the keyboard.
 *
 * A tablet's is held as a phone's: an iPad's Safari moved the window up to a
 * line pressed low in a page, and took as much of that back as the page then
 * brought the line up over the tools, so the line went back under them until
 * a letter was typed. A value low in a row's page stayed under its keyboard,
 * and the top bar was out of sight over all of them.
 */
export function holdPhoneWindow(page: HTMLElement) {
  const viewport = window.visualViewport;
  const zoomed = () => Boolean(viewport && Math.abs(viewport.scale - 1) > 0.01);
  const fieldInPage = () => {
    const field = document.activeElement;
    return field instanceof HTMLElement && (page.contains(field) || field.closest("[data-page-scroll]")) ? field : null;
  };
  let fingers = 0, returning = 0;
  let room: { scroller: HTMLElement; was: string } | null = null;
  const letRoomGo = () => {
    if (room) room.scroller.style.paddingBlockEnd = room.was;
    room = null;
  };
  // Room for `field` to come over `over` in the scroll holding it, with a keyboard up, where the scroll ends too soon.
  const makeRoom = (field: HTMLElement, bottom: number, over: number) => {
    const scroller = scrollOf(field, page);
    if (!scroller || !softKeyboardShown()) return;
    const lacking = Math.ceil(bottom - over - (scroller.scrollHeight - scroller.clientHeight - scroller.scrollTop));
    if (lacking < 1) return;
    if (room?.scroller !== scroller) {
      letRoomGo();
      room = { scroller, was: scroller.style.paddingBlockEnd };
    }
    scroller.style.paddingBlockEnd = `${(Number.parseFloat(getComputedStyle(scroller).paddingBlockEnd) || 0) + lacking}px`;
  };
  const putBack = (event?: Event) => {
    if (!softKeyboardShown()) letRoomGo();
    // The keyboard coming (the visible part shortened) may leave the window where it was, the field under it.
    const keyboardCame = event?.type === "resize";
    if (fingers || performance.now() < returning || (window.scrollY === 0 && !keyboardCame) || zoomed()) return;
    const field = fieldInPage();
    if (!field || !scrollOf(field, page) || (keyboardCame && field.closest("[data-cell-editor], [data-phone-value-box]"))) return;
    if (window.scrollY !== 0) window.scrollTo(window.scrollX, 0);
    const { element, bottom, top } = writtenFoot(field);
    const over = (viewport?.height ?? window.innerHeight) - PHONE_TOOLS_FOOT_GAP;
    makeRoom(element, bottom, over);
    bringLineOver(element, bottom, over, { gap: 0, top, page });
  };
  // A finger dragging what doesn't scroll (the top bar, the tools) drags the
  // window while the keyboard is up: it is let follow, then brought back
  // once the finger lifts, as the page bounces at its ends.
  const touched = (event: TouchEvent) => { fingers = event.touches.length; returning = 0; };
  const lifted = (event: TouchEvent) => {
    fingers = event.touches.length;
    if (fingers || window.scrollY === 0 || zoomed() || !fieldInPage()) return;
    returning = performance.now() + 600;
    window.scrollTo({ left: window.scrollX, top: 0, behavior: "smooth" });
  };
  const listening = { capture: true, passive: true };
  window.addEventListener("touchstart", touched, listening);
  window.addEventListener("touchend", lifted, listening);
  window.addEventListener("touchcancel", lifted, listening);
  window.addEventListener("scroll", putBack, { passive: true });
  viewport?.addEventListener("scroll", putBack);
  viewport?.addEventListener("resize", putBack);
  return () => {
    window.removeEventListener("touchstart", touched, listening);
    window.removeEventListener("touchend", lifted, listening);
    window.removeEventListener("touchcancel", lifted, listening);
    window.removeEventListener("scroll", putBack);
    viewport?.removeEventListener("scroll", putBack);
    viewport?.removeEventListener("resize", putBack);
    letRoomGo();
  };
}

/** The scroll in `page` that holds `element`, whether or not it has more than it shows yet; `page` itself at the most. */
function scrollOf(element: Element, page: HTMLElement): HTMLElement | null {
  for (let node: Element | null = element; node && node !== document.body; node = node.parentElement) {
    if (node instanceof HTMLElement && /(auto|scroll)/u.test(getComputedStyle(node).overflowY)) return node;
    if (node === page) break;
  }
  return null;
}
