import { fileNameInLine } from "../../../../shared-web/src/fileNames";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { i18next } from "@/i18n";
import { newId } from "@/lib/ids";
import { uploadWorkspaceFile, type UploadProgress } from "@/lib/storage";
import { uploadRefusalReason } from "@/lib/uploadRefusal";

/**
 * A comment holds up to ten files.
 */
const COMMENT_ATTACHMENT_LIMIT = 10;

/**
 * Files chosen past what a comment holds are refused together, nothing of
 * them added, and a window says how many it holds over a lone "OK"; the
 * files already there stay.
 */
function tellCommentAttachmentLimit() {
  void confirmAction({
    message: i18next.t("commentsPanel:attachments.limit", { count: COMMENT_ATTACHMENT_LIMIT }),
    confirmLabel: i18next.t("commentsPanel:attachments.limitOk"),
    cancelLabel: null,
  });
}

export type CommentDraftAttachment = {
  key: string;
  name: string;
  size: number;
  contentType: string;
  /** A picture's own pixels, shown at once while it goes up (CommentPendingAttachments). */
  preview?: string;
  /** Set once the file is in the workspace. */
  fileId?: string;
  /** The server hasn't answered its upload for a while; it goes on once it answers (lib/storage.ts). */
  waiting?: boolean;
  /** It couldn't go up: it stays, said so on its card, and holds the comment back till it is removed. */
  failed?: boolean;
};

export type CommentAttachmentDraft = ReturnType<typeof useCommentAttachmentDraft>;

/**
 * The files a comment being written holds: each goes
 * up to the workspace as it is picked, and the comment names the ones that
 * are up. Without a workspace, files can't be attached.
 */
export function useCommentAttachmentDraft({ workspaceId, pageId, held = 0, onError }: {
  workspaceId?: string;
  pageId: string;
  /** Files the comment already holds, as one being edited: they take room. */
  held?: number;
  onError?: (message: string) => void;
}) {
  const [items, setItems] = useState<CommentDraftAttachment[]>([]);
  const count = useRef(0);
  const uploads = useRef(new Map<string, AbortController>());
  const previews = useRef(new Map<string, string>());
  const report = useRef(onError);
  report.current = onError;

  useEffect(() => {
    const running = uploads.current;
    const shown = previews.current;
    return () => {
      for (const controller of running.values()) controller.abort();
      running.clear();
      for (const url of shown.values()) URL.revokeObjectURL(url);
      shown.clear();
    };
  }, []);

  const drop = useCallback((key: string) => {
    uploads.current.get(key)?.abort();
    uploads.current.delete(key);
    const preview = previews.current.get(key);
    if (preview) URL.revokeObjectURL(preview);
    previews.current.delete(key);
    setItems((current) => {
      const next = current.filter((item) => item.key !== key);
      count.current = next.length;
      return next;
    });
  }, []);

  const add = useCallback((files: readonly File[]) => {
    if (!workspaceId) return;
    if (files.length === 0) return;
    if (held + count.current + files.length > COMMENT_ATTACHMENT_LIMIT) {
      tellCommentAttachmentLimit();
      return;
    }
    const picked = files.map((file) => {
      const key = newId();
      const preview = file.type.startsWith("image/") ? URL.createObjectURL(file) : undefined;
      if (preview) previews.current.set(key, preview);
      return { file, item: { key, name: file.name, size: file.size, contentType: file.type, preview } satisfies CommentDraftAttachment };
    });
    count.current += picked.length;
    setItems((current) => [...current, ...picked.map(({ item }) => item)]);
    for (const { file, item } of picked) {
      const controller = new AbortController();
      uploads.current.set(item.key, controller);
      let waiting = false;
      const onProgress = (progress: UploadProgress) => {
        if (Boolean(progress.waiting) === waiting || controller.signal.aborted) return;
        waiting = Boolean(progress.waiting);
        setItems((current) => current.map((candidate) => candidate.key === item.key ? { ...candidate, waiting } : candidate));
      };
      void uploadWorkspaceFile(file, "comments", { workspaceId, pageId }, { signal: controller.signal, onProgress }).then((uploaded) => {
        if (controller.signal.aborted) return;
        uploads.current.delete(item.key);
        setItems((current) => current.map((candidate) => candidate.key === item.key
          ? { ...candidate, fileId: uploaded.fileId, name: uploaded.name || candidate.name, waiting: false }
          : candidate));
      }, (error: unknown) => {
        if (controller.signal.aborted) return;
        // Kept where it was picked, said so there, rather than dropped: the
        // comment would go without it, unseen where no message is shown.
        uploads.current.delete(item.key);
        setItems((current) => current.map((candidate) => candidate.key === item.key ? { ...candidate, waiting: false, failed: true } : candidate));
        report.current?.(uploadRefusalReason(error) ?? i18next.t("commentsPanel:attachments.uploadFailed", { name: fileNameInLine(item.name) }));
      });
    }
  }, [drop, held, pageId, workspaceId]);

  const clear = useCallback(() => {
    for (const controller of uploads.current.values()) controller.abort();
    uploads.current.clear();
    for (const url of previews.current.values()) URL.revokeObjectURL(url);
    previews.current.clear();
    count.current = 0;
    // Holding none, it stays as it was (useMemo below).
    setItems((current) => current.length ? [] : current);
  }, []);

  // The same object while nothing in it changes: every thread's reply box
  // holds the one draft, and a thread's card is drawn again only when what
  // it is given changes (CommentThreadCard).
  return useMemo(() => ({
    enabled: Boolean(workspaceId),
    items,
    add,
    remove: drop,
    clear,
    /** The workspace files of the files that are up. */
    fileIds: items.flatMap((item) => (item.fileId ? [item.fileId] : [])),
    /** A file not up, going up or failed: the comment waits, never sent without it. */
    uploading: items.some((item) => !item.fileId),
  }), [add, clear, drop, items, workspaceId]);
}
