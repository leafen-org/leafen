import { useEffect, type ReactNode } from "react";
import { usePageMoveRow, useSayDimmed } from "@/lib/dimmedRowTips";
import { usePageAccessHold, usePageFullAccess } from "@/lib/pageActionAccessContext";
import { useWorkspaceGuest } from "@/lib/pageReaderChrome";
import type { Page } from "@/types";

/**
 * A page's move list opened by its key (Cmd/Ctrl+Shift+P), or from its place
 * in the bar, by the rule of its menus' "옮기기" (usePageMoveRow): where that
 * is dimmed nothing opens, its reason is said, and the asking is let go of (`onKept`). Access not
 * read yet is waited for as a menu waits for it (usePageAccessHold).
 * `alone`: a database the page's body holds, opened alone, is what moves.
 */
export function PageMoveAllowed({ page, alone = false, onKept, children }: {
  page: Pick<Page, "id" | "parentId" | "workspaceId">;
  alone?: boolean;
  onKept: () => void;
  children: ReactNode;
}) {
  const guest = useWorkspaceGuest(page.workspaceId);
  const held = usePageAccessHold(page.id), aboveHeld = usePageAccessHold(guest ? page.parentId || undefined : undefined);
  const { moves, tip } = usePageMoveRow(page, guest, usePageFullAccess(page.id, true), alone), sayDimmed = useSayDimmed();
  const waits = held || aboveHeld, kept = !waits && !moves;
  useEffect(() => {
    if (!kept) return;
    sayDimmed(tip);
    onKept();
  }, [kept, onKept, sayDimmed, tip]);
  return waits || kept ? null : <>{children}</>;
}
