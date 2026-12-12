import { imeComposing } from "./fieldKeyBoundary";

/**
 * A choice a step of the page's ⌘Z or ⌘⇧Z chooses again — chosen blocks, a
 * view's rows or cards, the two joined — takes the first Shift+↑ or Shift+↓
 * after it as nothing, the next going on from it as ever (a line deleted, a
 * table's row trashed, a joined choice cut or deleted, then ⌘Z — the first
 * Shift+↑ or Shift+↓ leaves the choice as it was, the second stretches it).
 * A step that leaves the choice it found takes the first one as ever (a line
 * chosen and turned into a heading, then ⌘Z — the first Shift+↑ chooses the
 * line above with it). Any other key or a press
 * first ends it; a field with the focus, or a view's chosen cells, keep
 * their own.
 */
const CHOSEN = '[data-block-id][data-selected="true"], [data-row-selected="true"], [data-card-chosen]:not([hidden])';
const MODIFIERS = new Set(["Shift", "Meta", "Control", "Alt"]);
let stepped: readonly unknown[] | null = null, heard = false;

function shiftStep(event: KeyboardEvent) {
  return event.shiftKey && !event.metaKey && !event.ctrlKey && !event.altKey && (event.key === "ArrowUp" || event.key === "ArrowDown");
}

function typing() {
  const focus = document.activeElement;
  return focus instanceof HTMLElement && (focus.isContentEditable || focus.matches("input, textarea, select"));
}

/** What is chosen now: a block or a table's row by its id (drawn again, it is the same), anything else by itself. */
export function chosenNow(): readonly unknown[] {
  if (typeof document === "undefined") return [];
  return [...document.querySelectorAll(CHOSEN)].map((chosen) =>
    chosen.getAttribute("data-block-id") ?? chosen.getAttribute("data-table-row-id") ?? chosen);
}

function same(found: readonly unknown[], now: readonly unknown[]) {
  const before = new Set(found);
  return before.size === new Set(now).size && now.every((chosen) => before.has(chosen));
}

/**
 * A step of the page's history was taken, `found` chosen as it began: a
 * choice it leaves that is not the one it found takes its first Shift+↑ or
 * ↓ as nothing.
 */
export function noteChoiceStepped(found: readonly unknown[] = []) {
  stepped = found;
  if (heard || typeof window === "undefined") return;
  heard = true;
  // Before any view's or the page's own keys (the window's capture comes first).
  window.addEventListener("keydown", (event) => {
    if (!stepped || MODIFIERS.has(event.key)) return;
    const found = stepped;
    stepped = null;
    if (!shiftStep(event) || imeComposing(event) || typing()) return;
    const now = chosenNow();
    if (!now.length || same(found, now)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
  }, true);
  window.addEventListener("pointerdown", () => { stepped = null; }, true);
}
