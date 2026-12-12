import { type KeyboardEvent, type RefObject, useRef } from "react";
import { inlineEndKey } from "@/lib/readingDirection";
import type { BlockPageInAnchor } from "./blockActionMenuItems";

/**
 * "페이지 위치:" in a list of turns, the block menu's "전환" and the chosen
 * words' "전환" alike: its row opens the pages beside the list (PageInPicker),
 * by a press or Enter, or by the arrow toward the reading direction's end
 * while it is lit, as a submenu's row opens its list and the "/" menu's row
 * opens the same pages (caretPicker `beside`): → on the lit row opens the
 * pages, their search taking the letters typed next, from "/", from ⋮⋮ ›
 * "전환" and from the chosen words' "전환" alike.
 */
export function useTurnPageInRow(onPageIn: ((place: BlockPageInAnchor | null) => void) | undefined,
  listRef: RefObject<HTMLElement | null>, onLeaveList: () => void) {
  const rowRef = useRef<HTMLButtonElement>(null);
  /** Opens the pages beside the row; whether it could. */
  const open = () => {
    const row = rowRef.current, list = listRef.current;
    if (!onPageIn || !row || !list) return false;
    onPageIn({ row: row.getBoundingClientRect(), menu: list.getBoundingClientRect(), returnFocusRef: rowRef, onLeaveList });
    return true;
  };
  /** The list's key on its row, lit (`lit`): the arrow toward the reading direction's end opens the pages. Whether it took the key. */
  const openByKey = (event: KeyboardEvent<HTMLElement>, lit: boolean) => {
    if (!lit || event.key !== inlineEndKey(event.currentTarget) || event.shiftKey || event.altKey || event.ctrlKey || event.metaKey || !open()) return false;
    event.preventDefault(); event.stopPropagation();
    return true;
  };
  return { rowRef, open, openByKey };
}
