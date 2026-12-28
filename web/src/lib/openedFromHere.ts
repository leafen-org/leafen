import { createContext, useContext, useEffect } from "react";

/**
 * Heard as a menu, a window or its shade opens from within a place that waits
 * on them, wherever on the page it is drawn, and what it gives called as that
 * closes: the folded sidebar floating over the page (sidebarPeek.ts).
 */
export const OpenedFromHere = createContext<(() => () => void) | null>(null);

/** Tells the place it stands in, if one listens, that it is open. */
export function useOpenedFromHere(open: boolean) {
  const opened = useContext(OpenedFromHere);
  useEffect(() => (open ? opened?.() : undefined), [open, opened]);
}
