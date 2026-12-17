import { useCallback, useEffect, useLayoutEffect, useRef, useSyncExternalStore } from "react";
import { historyStepShown } from "@/lib/router";
import { useSideRowPeekItem } from "@/lib/sideRowPeekLayout";
import { closeSidePeekOnScreen } from "@/lib/sidePeekMotion";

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
 * fold goes as the peek narrows again or closes by its own close ("»",
 * Escape, a press beside it) — unless the person went on beside the wide
 * peek, which then leaves the sidebar folded as if they had folded it
 * (`foldForGood`): another item opened in the peek while it held the sidebar
 * folded, or the way back or forward taking the peek away, the step leaving
 * the page as it shows.
 *
 * Answers too what the person opening the sidebar (the bar's ☰, its key, the
 * Mac app's menu) does to the peek: the sidebar takes its room back, so a
 * peek that folds it closes as its "»" closes it, the sidebar opening as it
 * slides out; beside one that leaves the page room enough, the peek stays.
 */
export function useSidePeekFoldsSidebar(open: boolean, besidePeek: number, foldForGood: () => void): [boolean, () => void] {
  const folds = useSyncExternalStore(subscribeWindowWidth,
    () => open && window.innerWidth - besidePeek < SIDE_PEEK_LEAVES_PAGE, () => false);
  // Read as the sidebar opens: one press for every fold, so what the shell
  // hands its bars is not made anew as the fold comes and goes (AppShell).
  const foldsNow = useRef(folds);
  foldsNow.current = folds;
  const sidebarOpened = useCallback(() => { if (foldsNow.current) closeSidePeekOnScreen(); }, []);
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
  // Taken away by the way back or forward, the peek leaves the sidebar
  // folded from the frame it goes in, the person's fold from then on.
  const held = useRef(folds);
  const leftByHistory = held.current && !open && historyStepShown();
  useLayoutEffect(() => {
    held.current = folds;
    if (leftByHistory) foldForGood();
  }, [folds, leftByHistory, foldForGood]);
  return [folds || leftByHistory, sidebarOpened];
}
