import { createContext, useCallback, useRef } from "react";
import { pushRouteClosingWindow } from "@/lib/router";

type OpenPage = (href: string, leaving?: boolean) => void;

/**
 * What a version's pages open with — its rows', and on a phone its database's
 * own — on a touch screen's history alone, whose tables end each row's name in
 * "열기" as the database's own do there; null elsewhere, where a version's rows
 * offer nothing to press.
 */
export const PageHistoryRowOpen = createContext<OpenPage | null>(null);

/**
 * A page opened from a version opens behind the history, which stays
 * in front on the version it shows: closing the history, by whichever way,
 * shows that page. The last one opened is the one shown. One opened from a
 * calendar's day (`leaving`) closes the history with it, and shows at once.
 */
export function usePageHistoryRowOpen(onClosed: () => void) {
  const opened = useRef("");
  const onClose = useCallback(() => {
    onClosed();
    if (opened.current) pushRouteClosingWindow(opened.current);
  }, [onClosed]);
  const openRow: OpenPage = useCallback((href, leaving) => {
    opened.current = href;
    if (leaving) onClose();
  }, [onClose]);
  return { onClose, openRow };
}
