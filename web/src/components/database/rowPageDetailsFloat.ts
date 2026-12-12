import { useSyncExternalStore } from "react";

/** The width a side peek widens by to give its details panel a column beside the page (RowPageDetailsPanel.module.css). */
const DETAILS_COLUMN = 280;

const subscribe = (change: () => void) => {
  window.addEventListener("resize", change);
  return () => window.removeEventListener("resize", change);
};

/**
 * Whether a side peek's details panel hangs as a box under the peek's bar rather than standing as a column beside its
 * page: the column widens the peek by its 280, so it is one only while the window holds the peek so widened; in a
 * narrower window the panel lies over the page as a window of the bar's "페이지 정보", the peek keeping its width.
 * A peek over the page's middle and a page opened whole keep their column (`sidePeekWidth` undefined).
 */
export function useDetailsFloat(sidePeekWidth: number | undefined) {
  return useSyncExternalStore(subscribe,
    () => sidePeekWidth !== undefined && sidePeekWidth + DETAILS_COLUMN > window.innerWidth, () => false);
}
