import { useEffect, useMemo } from "react";
import { useMoveStanding } from "@/lib/movedWorkspace";
import { notePageOnlyRead, pageOnlyReadLast } from "@/lib/pageAccessWrittenDown";
import { usePageBusy } from "@/lib/pageBusy";

/**
 * Whether the open page is this person's to read and no more, as shared with
 * them: they neither change it nor comment on it. Not so of one that takes
 * nothing for now — in the trash, held by an operation, its workspace on its
 * way to another server. Until its read says, it is as it was when last
 * opened here. Nothing over its title will ever be theirs to press, so the
 * place kept for it goes (PageHeader.module.css).
 */
export function usePageOnlyRead(page: { id: string; workspaceId: string }, { userId, viewOnly, canComment, accessPending, inTrash }:
  { userId: string | undefined; viewOnly: boolean; canComment: boolean; accessPending: boolean; inTrash: boolean }): boolean {
  const busy = usePageBusy(page.id), leaving = useMoveStanding(page.workspaceId);
  const held = inTrash || Boolean(busy) || leaving !== "";
  const last = useMemo(() => accessPending && userId !== undefined && pageOnlyReadLast(userId, page.id), [accessPending, page.id, userId]);
  const reads = viewOnly && !canComment;
  useEffect(() => {
    if (userId !== undefined && !accessPending && !held) notePageOnlyRead(userId, page.id, reads);
  }, [accessPending, held, page.id, reads, userId]);
  return !held && (accessPending ? last : reads);
}
