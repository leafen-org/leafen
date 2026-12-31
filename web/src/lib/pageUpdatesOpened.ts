import { useSidebarLayout } from "@/components/shell/AppShell";
import { opensPageUpdates } from "./pageAnalyticsPanelService";
import { usePageCommentAccess } from "./pageActionAccessContext";
import { restoreClosedFor } from "./pageTrash";
import type { Page } from "@/types";

/**
 * Whether the page's "…" offers its updates to this reader: one who may edit
 * it, and on a phone one who may comment on it too (opensPageUpdates).
 */
export function useOpensPageUpdates(pageId: string, canEdit: boolean): boolean {
  const { phone } = useSidebarLayout(true);
  const comments = usePageCommentAccess(pageId, phone && !canEdit);
  return opensPageUpdates(canEdit, phone && comments === true);
}

/**
 * Whether the reader edits the page, as its updates ask it (opensPageUpdates).
 * A page in the trash, or under one there, takes no edits, but who may edit it
 * may still see who changed and deleted it: whoever may bring it back
 * (restoreClosedFor), as its menu, its bar's time and the panel beside it say alike.
 */
export function editsPageForUpdates(page: Pick<Page, "restoreClosed">, trashRoot: Pick<Page, "restoreClosed"> | null | undefined, canEdit: boolean): boolean {
  return trashRoot ? !restoreClosedFor(page, trashRoot) : canEdit;
}
