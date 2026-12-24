// A window opened over the screen takes the focus as it opens, and gives it
// back where it was as it closes: for those drawn on a window's ground of their
// own (.m-modal-back) rather than through Over (Confirm.tsx), which does the
// same for its own. A small window under a button (Under.tsx: a picker, a
// filter) closed by a key gives it back too. Watched in one place, so every
// such window, now and later, keeps to it; Tab in them is tabStops.ts's.
import { byKeys } from "./menuKeys";
import { keepOnScreen } from "./menuOnScreen";
import { followTab } from "./tabStops";

const opened = new Map<Element, Before>();

// Where the focus last was outside a window just drawn: one whose field takes
// it by itself has it already when the window is seen to open.
let last: HTMLElement | null = null;
// And outside every menu and small window too: a row pressed in one goes with
// it, and what it was opened from stays.
let still: HTMLElement | null = null;

/** Where the focus was as a window opened, the nearest first. */
export type Before = { at: HTMLElement | null; menuOf: HTMLElement | null };

/** Where the focus was as a window just drawn opened. */
export function focusBefore(back: Element | null): Before {
  const now = document.activeElement;
  const at = back?.contains(now) ? last : now instanceof HTMLElement && now !== document.body ? now : null;
  return { at, menuOf: still };
}

function took(back: Element) {
  if (opened.has(back) || back.classList.contains("m-modal-front")) return;
  const before = focusBefore(back);
  opened.set(back, before);
  // After what it holds has taken the focus by itself (a field's autofocus), on the next frame.
  requestAnimationFrame(() => {
    const shown = back.querySelector<HTMLElement>("[role=dialog], [role=alertdialog]");
    if (!shown || !back.isConnected || shown.contains(document.activeElement)) return;
    if (!shown.hasAttribute("tabindex")) shown.tabIndex = -1;
    shown.focus({ preventScroll: true });
  });
}

function gone(back: Element) {
  const before = opened.get(back);
  opened.delete(back);
  // Given back only where nothing else has taken it (the page has it).
  requestAnimationFrame(() => {
    const to = before && [before.at, before.menuOf].find((one) => one?.isConnected);
    if (to && (document.activeElement === document.body || document.activeElement === null)) to.focus({ preventScroll: true });
  });
}

// A small window stands right after what is under it (Under.tsx's Catch). Its opener is the button just pressed,
// where the press left the focus in a box beside it, or what had the focus.
const smalls = new Map<Element, HTMLElement | null>();
let pressed: { at: HTMLElement; when: number } | null = null;
function smallTook(under: Element) {
  keepOnScreen(under.nextElementSibling);
  smalls.set(under, pressed && performance.now() - pressed.when < 1000 ? pressed.at : still);
}
function smallGone(under: Element) {
  const to = smalls.get(under);
  smalls.delete(under);
  if (byKeys()) requestAnimationFrame(() => document.activeElement === document.body && to?.isConnected && to.focus({ preventScroll: true }));
}

/** Starts watching the screens for windows opening and closing, and decides where Tab goes. */
export function followDialogFocus(): void {
  followTab();
  document.addEventListener("focusin", (event) => {
    if (!(event.target instanceof HTMLElement)) return;
    const back = event.target.closest(".m-modal-back");
    if (back && !opened.has(back)) return;
    last = event.target;
    if (!last.closest('[role="menu"], .m-menu-catch + *')) still = last;
  }, true);
  document.addEventListener("pointerdown", (event) => {
    const at = event.target instanceof Element ? event.target.closest<HTMLElement>("button") : null;
    pressed = at && { at, when: performance.now() };
  }, true);
  document.addEventListener("keydown", () => (pressed = null), true);
  const each = (nodes: NodeList, kind: string, act: (one: Element) => void) => {
    for (const node of nodes) {
      if (!(node instanceof Element)) continue;
      if (node.matches(kind)) act(node);
      node.querySelectorAll(kind).forEach(act);
    }
  };
  new MutationObserver((records) => {
    for (const { removedNodes, addedNodes } of records) {
      each(removedNodes, ".m-modal-back", gone);
      each(removedNodes, ".m-menu-catch", smallGone);
      each(addedNodes, ".m-modal-back", took);
      each(addedNodes, ".m-menu-catch", smallTook);
    }
  }).observe(document.body, { childList: true, subtree: true });
}
