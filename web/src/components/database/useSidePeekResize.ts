import { useEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent } from "react";
import { inlineSign, inlineStartKey } from "@/lib/readingDirection";
import { followPress } from "../../../../shared-web/src/followPress";
import {
  clampRowPeekWidth, ROW_PEEK_FALLBACK_WIDTH, rowPeekMaxWidth, rowPeekMinWidth, storedRowPeekWidth, storeRowPeekWidth,
} from "./sidePeekWidth";

/**
 * A side peek's width: the one kept from the last, dragged by its edge or
 * stepped by its keys (arrows 24px, with Shift 80, Home and End to its
 * least and most), kept for the next as the drag or key ends.
 */
export function useSidePeekResize(mode: "side" | "center" | "full") {
  // `sign` is 1 left to right: a side peek at the window's end widens toward its start.
  const resizeStartRef = useRef<{ startX: number; startWidth: number; sign: 1 | -1 } | null>(null);
  const sideWidthRef = useRef(ROW_PEEK_FALLBACK_WIDTH);
  const [sideWidth, setSideWidth] = useState(storedRowPeekWidth);
  const [resizingSide, setResizingSide] = useState(false);
  useEffect(() => {
    sideWidthRef.current = sideWidth;
  }, [sideWidth]);
  useEffect(() => {
    if (!resizingSide) return;
    function move(event: PointerEvent) {
      if (!resizeStartRef.current) return;
      const next = clampRowPeekWidth(
        resizeStartRef.current.startWidth + (resizeStartRef.current.startX - event.clientX) * resizeStartRef.current.sign,
      );
      sideWidthRef.current = next;
      setSideWidth(next);
    }
    const before = sideWidthRef.current;
    function stop() {
      setResizingSide(false);
      resizeStartRef.current = null;
    }
    return followPress({
      moved: move,
      released: () => { stop(); storeRowPeekWidth(sideWidthRef.current); },
      givenUp: () => { stop(); setSideWidth(before); },
    });
  }, [resizingSide]);

  function commitSideWidth(next: number) {
    const width = clampRowPeekWidth(next);
    sideWidthRef.current = width;
    setSideWidth(width);
    storeRowPeekWidth(width);
  }

  function startSideResize(event: ReactPointerEvent<HTMLDivElement>) {
    if (mode !== "side" || event.button !== 0) return;
    event.preventDefault();
    resizeStartRef.current = { startX: event.clientX, startWidth: sideWidthRef.current, sign: inlineSign(event.currentTarget) };
    setResizingSide(true);
  }

  function onResizeKeyDown(event: ReactKeyboardEvent<HTMLDivElement>) {
    if (mode !== "side" || !["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const step = event.shiftKey ? 80 : 24;
    if (event.key === inlineStartKey(event.currentTarget)) commitSideWidth(sideWidthRef.current + step);
    else if (event.key !== "Home" && event.key !== "End") commitSideWidth(sideWidthRef.current - step);
    else if (event.key === "Home") commitSideWidth(rowPeekMinWidth());
    else commitSideWidth(rowPeekMaxWidth());
  }

  return { sideWidth, resizingSide, startSideResize, onResizeKeyDown };
}
