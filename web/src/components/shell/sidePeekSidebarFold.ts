import { useEffect, useRef, useSyncExternalStore } from "react";
import { useSideRowPeekItem } from "@/lib/sideRowPeekLayout";

// A side peek folds the sidebar where the page beside them would be left
// under this, and gives it back as the peek is narrowed.
const SIDE_PEEK_LEAVES_PAGE = 430;

function subscribeWindowWidth(onChange: () => void) {
  window.addEventListener("resize", onChange);
  return () => window.removeEventListener("resize", onChange);
}

/**
 * Whether the side peek beside the page (`open`, with `besidePeek` the room
 * the sidebar, a docked inbox and the peek take) folds the sidebar now. The
 * fold goes as the peek narrows again — unless another item was opened in
 * the peek while it held the sidebar folded: the person went on working
 * beside the wide peek, which then leaves the sidebar folded as if they had
 * folded it (`foldForGood`), after the peek narrows or closes too.
 */
export function useSidePeekFoldsSidebar(open: boolean, besidePeek: number, foldForGood: () => void): boolean {
  const folds = useSyncExternalStore(subscribeWindowWidth,
    () => open && window.innerWidth - besidePeek < SIDE_PEEK_LEAVES_PAGE, () => false);
  const item = useSideRowPeekItem();
  // The item shown as the peek came to fold the sidebar.
  const foldedFor = useRef<string | null>(null);
  useEffect(() => {
    if (!folds) {
      foldedFor.current = null;
      return;
    }
    if (foldedFor.current === null) foldedFor.current = item;
    else if (item !== null && item !== foldedFor.current) {
      foldedFor.current = item;
      foldForGood();
    }
  }, [folds, item, foldForGood]);
  return folds;
}
