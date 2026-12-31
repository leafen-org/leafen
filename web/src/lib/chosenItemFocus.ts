import { focusForLastPress } from "./lastPress";

// An item's own control its menu may come from: a card's tool ("⋯"), a timeline bar's button.
const ITEM_OWN_CONTROL = "[data-row-card-tools] button, [data-card-own-control]";
// A table's chosen row, and a timeline's table's, which wears its bar's choice (CardChoiceHalo).
const CHOSEN_ROW = '[data-row-selected="true"], :has(> [data-card-chosen])';

/**
 * An item its menu chose takes the focus back as the menu closes, on the
 * control the menu came from: a list's row, a board's, gallery's or
 * calendar's card, a timeline's bar (its own button), or the "⋯" among a
 * card's tools; a table's row by its title cell. Escape leaves it ringed, the
 * keys leading (a "⋯" with its tip), a press outside unringed, the item still
 * chosen (viewChoiceSteps.ts keepsViewChoice); ↑ ↓ then move the choice and
 * leave the focus there (cardSelection.tsx) — every view's right press and a
 * card's "⋯" alike, closed by Escape or a press outside. Any other control
 * of an item leaves it on the page (overlayLayer.ts focusGoesToPage).
 * A chosen row's title cell, a timeline's table's too, is that row's control, as the focus ⌘/
 * opened the row's menu from (useRowContextMenu): it is given back held for
 * the row, ringed after Escape, the row still chosen, a letter landing
 * nowhere (closed by a press outside, unringed).
 */
export function chosenItemControl(opener: Element | null | undefined): HTMLElement | null {
  if (!(opener instanceof HTMLElement)) return null;
  const item = opener.closest<HTMLElement>("[data-card-choice]");
  if (item?.querySelector(":scope > [data-card-chosen]") && (opener === item || opener.matches(ITEM_OWN_CONTROL))) return opener;
  if (opener.matches('[role="row"][data-row-selected="true"]')) return opener.querySelector<HTMLElement>('[role="gridcell"][data-title="true"]');
  if (opener.matches('[role="gridcell"][data-title="true"]') && opener.closest('[role="row"]')?.matches(CHOSEN_ROW)) return opener;
  return null;
}

/**
 * Gives the focus back to a chosen item's control (chosenItemControl), else to
 * the opener. A table's title cell takes it for its row, not as a chosen
 * cell (data-row-focus, rowHoldsCellFocus): drawn with no chosen edge, only
 * the keyboard's ring while the keys lead, a letter landing nowhere, ↑ ↓
 * moving the rows' choice with the focus and its ring staying, Escape letting
 * the rows go, and Enter writing that row's title, the rows let go (after
 * Escape and after a press on the page's margin alike). Given back after a
 * press, it is the press's, ringless, whatever keys led or were typed into
 * the menu (focusForLastPress). A press on
 * the cell chooses it as any press does.
 */
export function focusChosenItem(opener: HTMLElement, options?: FocusOptions) {
  const control = chosenItemControl(opener);
  holdForChosenRow(control ?? opener);
  if (control) focusForLastPress(control, options);
  else opener.focus(options);
}

/**
 * Marks a title cell as holding the focus for its table's chosen rows, before
 * the focus is given back to it; any other control is left as it is. Whatever
 * closes and gives the focus back asks this first (focusWhenFree,
 * giveFocusBack): the cell taking it unmarked is a cell chosen, which lets the
 * rows go (rowsOrCells.ts), and Delete then emptied the row's title. ↑ ↓ move
 * the choice to another row and leave the focus on this cell, so any row
 * chosen in its table will do: one that chooses rows chooses no cell.
 */
export function holdForChosenRow(control: HTMLElement) {
  if (control.matches('[role="gridcell"][data-title="true"]') && control.closest('[role="grid"]')?.querySelector(`[role="row"]:is(${CHOSEN_ROW})`)) holdForRow(control);
}

function holdForRow(cell: HTMLElement) {
  cell.dataset.rowFocus = "true";
  const release = (event: Event) => {
    // The window left for another keeps the focus on the cell, which hears it again as the window comes back.
    if (event.type === "blur" && document.activeElement === cell) return;
    delete cell.dataset.rowFocus;
    cell.removeEventListener("blur", release);
    cell.removeEventListener("pointerdown", release, true);
  };
  cell.addEventListener("blur", release);
  cell.addEventListener("pointerdown", release, true);
}

/** Whether a table's cell holds the focus for its row rather than as a chosen cell (focusChosenItem). */
export function rowHoldsCellFocus(cell: Element | null | undefined) {
  return cell instanceof HTMLElement && cell.dataset.rowFocus === "true";
}
