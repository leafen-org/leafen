import { fileNameInLine } from "../../../../shared-web/src/fileNames";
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

/** Where files put in a comment go, how many it holds already, and who hears of one that couldn't go up. */
export type CommentFilesTo = { workspaceId: string; pageId: string; held: number; onError?: (message: string) => void };

/**
 * The files a comment being written holds: each goes up to the workspace as
 * it is picked, and the comment names the ones that are up. They are held
 * here rather than in what draws the field, so a comment kept as its field
 * goes keeps them, one still going up among them (commentDraftsKept.ts).
 */
export type CommentFilesStore = ReturnType<typeof createCommentFilesStore>;

export function createCommentFilesStore(initial: CommentDraftAttachment[] = []) {
  let items = initial;
  const listeners = new Set<() => void>(), uploads = new Map<string, AbortController>(), previews = new Map<string, string>();
  const set = (next: CommentDraftAttachment[]) => {
    if (next === items) return;
    items = next;
    for (const listener of [...listeners]) listener();
  };
  const change = (key: string, now: Partial<CommentDraftAttachment>) => set(items.map((item) => item.key === key ? { ...item, ...now } : item));
  const forget = (key: string) => {
    uploads.get(key)?.abort();
    uploads.delete(key);
    const preview = previews.get(key);
    if (preview) URL.revokeObjectURL(preview);
    previews.delete(key);
  };
  return {
    get: () => items,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    remove(key: string) {
      forget(key);
      set(items.filter((item) => item.key !== key));
    },
    /** Takes in the files another comment held, those that are up. */
    take(files: readonly CommentDraftAttachment[]) {
      const up = files.filter((file) => file.fileId && !items.some((item) => item.fileId === file.fileId)).map(({ preview: _, ...file }) => file);
      if (up.length) set([...items, ...up].slice(0, COMMENT_ATTACHMENT_LIMIT));
    },
    /** Holds the files the comment has in another tab, beside those going up from here. */
    heard(files: readonly CommentDraftAttachment[]) {
      const there = files.map((file) => items.find((item) => item.fileId === file.fileId) ?? file), here = items.filter((item) => !item.fileId);
      if (there.length + here.length !== items.length || there.some((file) => !items.includes(file))) set([...there, ...here]);
    },
    clear() {
      for (const key of new Set([...uploads.keys(), ...previews.keys()])) forget(key);
      // Holding none, it stays as it was.
      if (items.length) set([]);
    },
    add(files: readonly File[], { workspaceId, pageId, held, onError }: CommentFilesTo) {
      if (files.length === 0) return;
      if (held + items.length + files.length > COMMENT_ATTACHMENT_LIMIT) {
        tellCommentAttachmentLimit();
        return;
      }
      const picked = files.map((file) => {
        const key = newId();
        const preview = file.type.startsWith("image/") ? URL.createObjectURL(file) : undefined;
        if (preview) previews.set(key, preview);
        return { file, item: { key, name: file.name, size: file.size, contentType: file.type, preview } satisfies CommentDraftAttachment };
      });
      set([...items, ...picked.map(({ item }) => item)]);
      for (const { file, item } of picked) {
        const controller = new AbortController();
        uploads.set(item.key, controller);
        let waiting = false;
        const onProgress = (progress: UploadProgress) => {
          if (Boolean(progress.waiting) === waiting || controller.signal.aborted) return;
          waiting = Boolean(progress.waiting);
          change(item.key, { waiting });
        };
        void uploadWorkspaceFile(file, "comments", { workspaceId, pageId }, { signal: controller.signal, onProgress }).then((uploaded) => {
          if (controller.signal.aborted) return;
          uploads.delete(item.key);
          change(item.key, { fileId: uploaded.fileId, name: uploaded.name || item.name, waiting: false });
        }, (error: unknown) => {
          if (controller.signal.aborted) return;
          // Kept where it was picked, said so there, rather than dropped: the
          // comment would go without it, unseen where no message is shown.
          uploads.delete(item.key);
          change(item.key, { waiting: false, failed: true });
          onError?.(uploadRefusalReason(error) ?? i18next.t("commentsPanel:attachments.uploadFailed", { name: fileNameInLine(item.name) }));
        });
      }
    },
  };
}

/** The files of a kept comment that are up, as this browser keeps them: without their pixels. */
export function keptFilesOf(value: unknown): CommentDraftAttachment[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((item: Partial<CommentDraftAttachment> | null) => typeof item?.fileId === "string" && typeof item.name === "string"
    ? [{ key: String(item.key ?? item.fileId), name: item.name, size: Number(item.size) || 0, contentType: String(item.contentType ?? ""), fileId: item.fileId }] : []);
}
