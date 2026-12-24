// The sidebar's rows as one tree: Tab comes into it once — at the open
// conversation's row, else the first — and leaves it once; inside, ↑ and ↓ go
// from row to row (Home and End to the first and the last), ← folds a section's
// head or goes from a row up to its head, → unfolds a head or goes into it. A
// row's own buttons (a head's +, ⋮) are pressed, not tabbed to.
import { useLayoutEffect, type KeyboardEvent, type RefObject } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

const ITEM = '[role="treeitem"]';

// The tree's items as they are shown, in their order: none under a bulk
// managing's veil or a closed part.
function items(tree: HTMLElement): HTMLElement[] {
  return [...tree.querySelectorAll<HTMLElement>(ITEM)].filter((item) => !item.closest("[inert]") && item.getClientRects().length > 0);
}

/** Keeps one of the tree's items for Tab to come to: the open
 * conversation's, else the one the keys left it on, else the first — looked
 * at again as what is open or shown changes (`shown`), not as each message
 * comes. */
export function useTreeEntry(tree: RefObject<HTMLElement | null>, shown: unknown[]) {
  useLayoutEffect(() => {
    const own = tree.current;
    if (!own) return;
    const all = items(own);
    const current = all.find((item) => item.getAttribute("aria-current") === "true");
    const kept = all.find((item) => item.tabIndex === 0);
    const entry = current ?? kept ?? all[0];
    for (const item of all) if (item !== entry && item.tabIndex === 0) item.tabIndex = -1;
    if (entry && entry.tabIndex !== 0) entry.tabIndex = 0;
  }, shown);
}

// Focuses an item, the one Tab comes back to while no conversation is open.
function go(tree: HTMLElement, item: HTMLElement | undefined) {
  if (!item) return;
  if (!tree.querySelector(`${ITEM}[aria-current="true"]`)) {
    for (const other of items(tree)) other.tabIndex = other === item ? 0 : -1;
  }
  item.focus();
  item.scrollIntoView({ block: "nearest" });
}

/** The tree's keys, on its list. */
export function onTreeKey(event: KeyboardEvent<HTMLElement>) {
  const tree = event.currentTarget;
  const item = (event.target as HTMLElement).closest<HTMLElement>(ITEM);
  if (!item || !tree.contains(item) || event.altKey || event.metaKey || event.ctrlKey) return;
  const shown = items(tree);
  const at = shown.indexOf(item);
  const head = item.getAttribute("aria-level") === "1" && item.hasAttribute("aria-expanded");
  const open = item.getAttribute("aria-expanded") === "true";
  let next: HTMLElement | undefined;
  switch (event.key) {
    case "ArrowDown":
      next = shown[at + 1];
      break;
    case "ArrowUp":
      next = shown[at - 1];
      break;
    case "Home":
      next = shown[0];
      break;
    case "End":
      next = shown[shown.length - 1];
      break;
    case backKey():
      if (head && open) {
        event.preventDefault();
        item.querySelector<HTMLElement>(".m-section-head")?.click();
        return;
      }
      if (item.getAttribute("aria-level") === "2") next = shown.slice(0, at).reverse().find((one) => one.getAttribute("aria-level") === "1");
      break;
    case aheadKey():
      if (head && !open) {
        event.preventDefault();
        item.querySelector<HTMLElement>(".m-section-head")?.click();
        return;
      }
      if (head) next = shown[at + 1]?.getAttribute("aria-level") === "2" ? shown[at + 1] : undefined;
      break;
    default:
      return;
  }
  event.preventDefault();
  go(tree, next);
}
