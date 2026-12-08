import { keyboardShortening } from "@/lib/softKeyboard";

/**
 * Where a short list at the screen's bottom (PhoneSheetMenu) stands while a
 * field in it is typed in, under a soft keyboard that shortens the window
 * (Android Chrome: iosViewport.ts's resizes-content). Notion's browser keeps
 * its window whole and moves what shows instead (seen 2026-12-08 on a Galaxy
 * A90 at 411, in two tabs at different times: a schedule's "매" field, the
 * end's "실행 횟수" and a condition search): the list keeps the place and
 * height it had without the keyboard, its foot behind the keyboard, and what
 * shows moves up only as far as the browser brings the field into sight —
 * not at all where the field already shows over the keyboard, else until the
 * field's middle stands at the middle of what shows (Notion's 198 under the
 * top of the 388 there), and no further than the keyboard is tall (Notion's
 * goes on 56 more over a blank band where Chrome's bottom bar stood, which a
 * window the keyboard shortens has not); a field the rows then leave out of
 * sight as they change (a search that finds nothing) comes up with the rest
 * of its list, the list's foot just over the keyboard — its "결과 없음" row
 * under the field. So here every list keeps
 * its height and place without the keyboard, less that one move, as Notion's
 * whole window moves; a list in a wider touch screen's window
 * (sheetWindow.ts) stays as it is, and so does one under a keyboard raised
 * for a field elsewhere. iPhone Safari keeps its window under the keyboard
 * (none shortens it) and brings the field into sight itself.
 */
const open = new Map<HTMLElement, string>();
// How far what shows is moved up while a field in a list is typed in, and under how tall a keyboard; null with none.
let moved: { up: number; under: number; field: HTMLElement | null } | null = null;
let observer: ResizeObserver | null = null;

const untyped = new Set(["button", "checkbox", "radio", "range", "color", "file", "submit", "reset", "image", "hidden"]);

function typedField(): HTMLElement | null {
  const active = document.activeElement;
  if (!(active instanceof HTMLElement)) return null;
  const typed = active.isContentEditable || active instanceof HTMLTextAreaElement
    || (active instanceof HTMLInputElement && !untyped.has(active.type));
  return typed && [...open.keys()].some((menu) => !menu.hasAttribute("data-sheet-window") && menu.contains(active)) ? active : null;
}

// Held below the window's foot it is fixed there, not laid on the page: a part under the foot would give the
// window room to scroll, and the browser scrolls it to show a field the rows leave there (46px as a search found
// nothing, the top bar with it).
function write(menu: HTMLElement, bottom: string, maxHeight: string) {
  const position = bottom ? "fixed" : "";
  if (menu.style.position !== position) menu.style.position = position;
  if (menu.style.bottom !== bottom) menu.style.bottom = bottom;
  if (menu.style.maxHeight !== maxHeight) menu.style.maxHeight = maxHeight;
}

// Each list's height without the keyboard, read while none is up.
function rest() {
  for (const menu of open.keys()) {
    write(menu, "", "");
    open.set(menu, getComputedStyle(menu).maxHeight);
  }
}

function place() {
  const shortening = keyboardShortening();
  const field = shortening > 0 ? typedField() : null;
  if (!shortening || (!field && moved === null)) {
    if (moved !== null || !shortening) rest();
    moved = null;
    return;
  }
  const at = (up: number) => {
    for (const [menu, height] of open) {
      if (menu.hasAttribute("data-sheet-window")) write(menu, "", "");
      else write(menu, `${up - shortening}px`, height);
    }
  };
  // A keyboard still opening, or grown or shrunk, is measured again from the lists' place without it, as the browser does.
  let up = moved?.under === shortening ? moved.up : field ? 0 : Math.min(moved?.up ?? 0, shortening);
  at(up);
  // The keyboard on its way down for a field let go keeps the lists where they stood until it is gone.
  if (field) {
    const box = field.getBoundingClientRect(), shows = window.innerHeight;
    const typedOn = moved?.under === shortening && moved.field === field;
    if (box.top < 0 || box.bottom > shows) {
      // Left under the keyboard as its rows change, the field comes up with the rest of its list, the list's foot just
      // over the keyboard while the field stays in sight: Notion's search finding nothing shows its "결과 없음" row there,
      // under the field (seen 2026-12-08 on the A90 at 411, in two tabs).
      const foot = [...open.keys()].find((menu) => menu.contains(field))?.getBoundingClientRect().bottom ?? box.bottom;
      const by = !typedOn ? box.top + box.height / 2 - shows / 2 : box.top < 0 ? box.top : Math.min(foot - shows, box.top);
      up = Math.min(shortening, Math.max(0, up + by));
      at(up);
    }
  }
  moved = { up, under: shortening, field };
}

const listening = { capture: true, passive: true };

/** Keeps `menu` where Notion's stands over a soft keyboard while it is open; returns what stops it. */
export function holdSheetMenuOverKeyboard(menu: HTMLElement | null | undefined): () => void {
  if (!menu || typeof window === "undefined") return () => {};
  if (open.size === 0) {
    window.addEventListener("resize", place);
    window.visualViewport?.addEventListener("resize", place);
    document.addEventListener("focusin", place, listening);
    document.addEventListener("focusout", place, listening);
    observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(place);
  }
  open.set(menu, keyboardShortening() > 0 ? "" : getComputedStyle(menu).maxHeight);
  observer?.observe(menu);
  place();
  return () => {
    observer?.unobserve(menu);
    open.delete(menu);
    write(menu, "", "");
    if (open.size > 0) {
      place();
      return;
    }
    moved = null;
    observer?.disconnect();
    observer = null;
    window.removeEventListener("resize", place);
    window.visualViewport?.removeEventListener("resize", place);
    document.removeEventListener("focusin", place, listening);
    document.removeEventListener("focusout", place, listening);
  };
}
