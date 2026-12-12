import { escapeClosing } from "@/lib/overlayLayer";
import { SIDE_PEEK } from "@/lib/peekBesideEscape";
import { holdsPlaced } from "@/lib/popoverLayer";
import { keepsViewChoice } from "./viewChoiceSteps";

/**
 * Whether an Escape pressed now is the window's or menu's open over a view
 * rather than the view's chosen items' (a table's held cell, its ticked rows,
 * a card view's chosen cards, inside `view`): the one Escape closes
 * (escapeClosing), wherever the focus is — on the control that opened it, in
 * it or on the page, a window whose press keeps the view's choice
 * (keepsViewChoice: a menu, dialog or list, the view's own controls' windows)
 * that neither holds the view nor stands beside the page as a side peek. Such
 * a window takes the Escape before the items and alone: it closes, the items
 * staying chosen. A side peek beside the page, or a peek holding the view,
 * closes with the items let go (peekBesideEscape.ts), and so does a panel
 * beside the page as before.
 */
export function escapeForWindowOver(view: Element | null | undefined, event: { target?: EventTarget | null }) {
  const top = escapeClosing(event);
  // A layer's box may only hold its window: the chosen tab's menu draws its dialog inside a plain box.
  const shown = top?.querySelector(':scope > :is([role="menu"], [role="dialog"], [role="listbox"])') ?? top;
  return Boolean(top && shown && view && keepsViewChoice(shown) && !holdsPlaced(top, view) && !top.matches(SIDE_PEEK));
}
