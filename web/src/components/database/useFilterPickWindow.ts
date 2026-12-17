import { type RefObject, useLayoutEffect, useRef } from "react";
import { scrollingAncestor } from "@/lib/useWindowedRows";
import { usePickerWindow } from "@/lib/usePickerWindow";
import type { FilterPick } from "./filterPickLists";

/**
 * The lines of a filter's people or pages that are drawn: all of them up to
 * 100, as a long picker's (usePickerWindow), else those around what the box
 * that scrolls the list shows — the list itself under a pill's or a colour
 * rule's search, a phone's sheet — and the one lit. Drawn whole, a related database of 10,000
 * pages held the press that opened it for seconds, and drew every line again
 * as the pointer went from one to the next.
 */
export function useFilterPickWindow(shown: readonly FilterPick[], { size, gap = 0, lit = -1, listRef: given }: {
  /** A line's height before it is measured, and the space between two. */
  size: number;
  gap?: number;
  /** The line lit, always drawn; -1 for none. */
  lit?: number;
  /** The list, where whoever draws it holds it. */
  listRef?: RefObject<HTMLDivElement | null>;
}) {
  const own = useRef<HTMLDivElement>(null), listRef = given ?? own, scrollRef = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => {
    const list = listRef.current;
    scrollRef.current = list && (scrollsItself(list) ? list : scrollingAncestor(list));
  });
  return { listRef, drawn: usePickerWindow({ scrollRef, open: true, count: shown.length, lines: shown, keyAt: (index) => shown[index]!.id,
    sizeAt: () => size, gap, focused: lit }) };
}

const scrollsItself = (list: HTMLElement) => /(auto|scroll)/u.test(window.getComputedStyle(list).overflowY);
