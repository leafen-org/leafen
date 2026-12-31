import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { createCommentFilesStore, type CommentFilesStore } from "./commentFilesStore";

export type { CommentDraftAttachment } from "./commentFilesStore";

export type CommentAttachmentDraft = ReturnType<typeof useCommentAttachmentDraft>;

/**
 * The files a comment being written holds (commentFilesStore.ts), which go
 * with its field unless the comment is kept (`kept`). Without a workspace,
 * files can't be attached.
 */
export function useCommentAttachmentDraft({ workspaceId, pageId, held = 0, kept, onError }: {
  workspaceId?: string;
  pageId: string;
  /** Files the comment already holds, as one being edited: they take room. */
  held?: number;
  /** Where a comment kept as its field goes keeps its files (commentDraftsKept.ts). */
  kept?: CommentFilesStore;
  onError?: (message: string) => void;
}) {
  const [own] = useState(createCommentFilesStore);
  const store = kept ?? own;
  const items = useSyncExternalStore(store.subscribe, store.get, store.get);
  const report = useRef(onError);
  report.current = onError;
  useEffect(() => () => own.clear(), [own]);

  const add = useCallback((files: readonly File[]) => {
    if (workspaceId) store.add(files, { workspaceId, pageId, held, onError: (message) => report.current?.(message) });
  }, [held, pageId, store, workspaceId]);

  // The same object while nothing in it changes: every thread's reply box
  // holds the one draft, and a thread's card is drawn again only when what
  // it is given changes (CommentThreadCard).
  return useMemo(() => ({
    enabled: Boolean(workspaceId),
    items,
    add,
    remove: store.remove,
    clear: store.clear,
    /** The workspace files of the files that are up. */
    fileIds: items.flatMap((item) => (item.fileId ? [item.fileId] : [])),
    /** A file not up, going up or failed: the comment waits, never sent without it. */
    uploading: items.some((item) => !item.fileId),
  }), [add, items, store, workspaceId]);
}
