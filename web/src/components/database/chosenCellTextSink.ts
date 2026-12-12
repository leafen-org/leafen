/**
 * Where a chosen cell holds the page's selection in a browser with no
 * EditContext (WebKit: Safari and the desktop app) while nothing else on the
 * page holds it in its words: an empty editing place of its own, unseen, in
 * the cell's shadow tree. WebKit sends text that comes with no key of its own
 * — the emoji window's, dictation's — only where an editing place holds the
 * selection, and with none — a choice's picker closed by a press on the
 * page's words, the focus given back to its cell — it went nowhere. In the
 * cell's own shadow tree the place keeps the cell holding the focus, its
 * keys, presses and pastes the cell's own, and no focus moves as it takes the
 * selection; the cell's children show through it as before.
 */
const places = new WeakMap<HTMLElement, HTMLElement>();

function placeOf(cell: HTMLElement): HTMLElement | null {
  const made = places.get(cell);
  if (made) return made;
  // A cell drawing a shadow tree of its own keeps it.
  if (cell.shadowRoot || typeof cell.attachShadow !== "function") return null;
  let root: ShadowRoot;
  try { root = cell.attachShadow({ mode: "closed" }); } catch { return null; }
  root.append(document.createElement("slot"));
  const place = document.createElement("span");
  place.setAttribute("aria-hidden", "true");
  place.tabIndex = -1;
  place.spellcheck = false;
  place.setAttribute("autocorrect", "off");
  place.setAttribute("autocapitalize", "off");
  // At the cell's start, where the emoji window stands by it; nothing of it shows or takes the pointer.
  place.style.cssText = "position:absolute;inset-block-start:0;inset-inline-start:0;inline-size:1px;block-size:100%;overflow:hidden;"
    + "opacity:0;caret-color:transparent;outline:none;pointer-events:none;white-space:pre";
  root.append(place);
  places.set(cell, place);
  return place;
}

/**
 * Gives the focused `cell` its unseen editing place with the selection in it;
 * returns what takes it back — the focus left on the cell with no selection,
 * unless it is going elsewhere — or null where the cell cannot have one.
 */
export function holdCellTextPlace(cell: HTMLElement): ((keepFocus: boolean) => void) | null {
  const place = placeOf(cell);
  if (!place) return null;
  place.contentEditable = "true";
  place.replaceChildren();
  place.focus({ preventScroll: true });
  const release = (keepFocus: boolean) => {
    if (place.contentEditable !== "true") return;
    // The focus goes back to the cell itself first, unseen as it came: no focus leaves the cell.
    const kept = keepFocus && document.activeElement === cell;
    if (kept) cell.focus({ preventScroll: true });
    place.contentEditable = "false";
    place.replaceChildren();
    if (kept) window.getSelection()?.removeAllRanges();
  };
  if (document.activeElement !== cell) { release(false); return null; }
  return release;
}
