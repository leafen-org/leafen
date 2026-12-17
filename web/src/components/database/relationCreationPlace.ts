import type { RefObject } from "react";
import {
  placeAround, popoverRectAt, popoverRectOf, type PopoverRequest, type PopoverSize, type PopoverViewport,
} from "@/lib/popoverPlacement";
import { inlineStartX, readsRightToLeft } from "@/lib/readingDirection";
import { toolbarMenuColumn } from "./databaseToolbarModel";
import { EXISTING_FIRST_SHOWN as FIRST_SHOWN } from "./linkableSources";
import { databaseToolbarOf, toolbarButtonsEnd } from "./useDatabaseToolbarController";
import { panelDock } from "./useDockedPanelTop";

// The picker's height with the databases first listed and "N개 더 보기": its search 48, its heading 34, five 45px sources
// 1px apart, the more line and the foot.
const PICKER_HEIGHT = 48 + 34 + FIRST_SHOWN * 46 - 1 + 29 + 4;

export type RelationCreationPlace =
  // `bare`: by what it was opened from, it has no head, as when opened by
  // its new property's button or line.
  | { kind: "popover"; request: (size: PopoverSize, viewport: PopoverViewport) => PopoverRequest; holder?: HTMLElement; bare?: true }
  | { kind: "docked"; dock?: RefObject<HTMLElement | null>; holder?: HTMLElement }
  | { kind: "modal" };

/**
 * Where the window opens (at 1280px): an inline database's where its view
 * settings open, 3px under the settings button from 6px past the toolbar's
 * end; a database's own page's at the window's right under its toolbar row,
 * as its settings panel; from the settings themselves, in their place; from
 * a new property's button or line, by it. A phone, and any other place with
 * no toolbar, keep the window over the screen.
 */
export function relationCreationPlace(anchor: HTMLElement | null | undefined, phone: boolean, ownPage: boolean): RelationCreationPlace {
  if (!anchor || phone) return { kind: "modal" };
  // From a database page's "속성 추가" it opens under the button, its start at the
  // button's, 1px off, or over it where the room under it is short; from a layout
  // builder's "+", by its "관계형" line, its middle on the line's, 4px off. Its side
  // is chosen by the picker's full height, which it holds from opening, so
  // it stays as its sources come and as it turns to "새 관계형".
  const row = anchor.closest("[data-row-add-property-row]");
  if (row || anchor.closest("[data-layout-add-menu]")) {
    return { kind: "popover", bare: true, request: (size, viewport) => {
      const opener = popoverRectOf(anchor)!;
      const cap = Math.round(viewport.height * 0.8);
      return placeAround(opener, size, viewport, row
        ? { gap: 1, cap, sideBy: PICKER_HEIGHT }
        : { gap: 4, cap, sideBy: PICKER_HEIGHT, align: "center" });
    } };
  }
  const holder = anchor.closest<HTMLElement>("[data-database-view-settings]");
  if (holder?.dataset.dockedPanel === "true") return { kind: "docked", dock: panelDock(holder), holder };
  if (holder) {
    return { kind: "popover", holder, request: (size, viewport) => {
      const at = holder.getBoundingClientRect();
      return placeAround(popoverRectAt({ top: at.top, bottom: at.top, left: inlineStartX(at, 0, holder), contextElement: holder }), size, viewport,
        { gap: 0, margin: 12, keepSide: true });
    } };
  }
  const toolbar = databaseToolbarOf(anchor);
  if (!toolbar) return { kind: "modal" };
  if (ownPage) return { kind: "docked", dock: { current: toolbar } };
  return { kind: "popover", request: (size, viewport) => {
    const trigger = toolbar.querySelector<HTMLElement>("[data-database-settings-trigger]");
    const opener = trigger && trigger.getBoundingClientRect().width > 0 ? trigger : toolbar;
    const rect = popoverRectOf(opener)!;
    const column = toolbarMenuColumn(rect, "view", viewport.width, toolbarButtonsEnd(opener), undefined, readsRightToLeft(opener));
    return placeAround({ ...rect, left: column.left, right: column.left }, size, viewport, { gap: column.gap, margin: column.margin });
  } };
}
