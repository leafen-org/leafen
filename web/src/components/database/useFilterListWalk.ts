import { type KeyboardEvent, type PointerEvent, type RefObject, useLayoutEffect, useRef, useState } from "react";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useEdgeFade } from "@/lib/edgeFade";
import { useLitLineScroll } from "@/lib/menuKeyScroll";

/** A list that holds the keys itself, having no search over it: what it opens in gives it the focus. */
export const FILTER_LIST_WITH_KEYS = "[data-filter-list-keys]";

/**
 * The line a filter's search lights in the list under it — its options,
 * people or pages —, the search keeping the keys: the first as it opens and
 * as the words change, ↑ and ↓ moving it, round at either end, Enter choosing
 * it, the pointer lighting the one it moves over. The list, which scrolls by
 * itself under the search (filterChoiceList.module.css), follows the line the
 * keys light as every menu does (useLitLineScroll), fades at an end it runs
 * on past, and starts again from its top as the words change. A line the keys
 * lit wears the keyboard's ring, the field's going while it does. A list with
 * no search takes the keys itself, Space choosing its line too.
 */
export function useFilterListWalk({ listRef, count, content, onChoose }: {
  listRef: RefObject<HTMLElement | null>;
  count: number;
  /** What the list shows: its fade is measured again as it changes. */
  content: unknown;
  onChoose(index: number): void;
}) {
  const [lit, setLit] = useState(0), [byKeys, setByKeys] = useState(false);
  const litIndex = Math.min(lit, count - 1);
  useLitLineScroll(listRef, litIndex);
  // The words changed: the next drawing's list starts from its top, the pointer's too.
  const toTop = useRef(false);
  useLayoutEffect(() => {
    if (toTop.current && listRef.current) listRef.current.scrollTop = 0;
    toTop.current = false;
  });
  useEdgeFade(listRef, content);
  return {
    litIndex,
    /** Spread on the field's box: the ring is the list's. */
    field: { "data-keys-in-list": byKeys ? "" : undefined },
    /** Spread on a line by its place in the list. */
    line: (index: number) => ({
      "data-lit": index === litIndex ? "true" : undefined,
      "data-lit-by-keys": index === litIndex && byKeys ? "" : undefined,
      // A list the keys scroll under a still mouse sends it a move that goes nowhere, which lights nothing.
      onPointerMove: (event: PointerEvent) => {
        if (index === litIndex && !byKeys || event.pointerType === "mouse" && !event.movementX && !event.movementY) return;
        setLit(index); setByKeys(false);
      },
    }),
    /** What the list shows changed under the light: it goes to this line. */
    light(index: number) { setLit(index); setByKeys(false); },
    /** The words changed. */
    restart() { toTop.current = true; setLit(0); },
    onKeyDown(event: KeyboardEvent) {
      if (imeComposing(event)) return;
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        if (!count) return;
        setLit((litIndex + (event.key === "ArrowDown" ? 1 : count - 1)) % count); setByKeys(true);
      } else if ((fieldEnter(event) || event.key === " " && event.target === listRef.current) && litIndex >= 0) {
        event.preventDefault(); setByKeys(true); onChoose(litIndex);
      }
    },
  };
}
