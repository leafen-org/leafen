import { fileNameInLine, shownFileName } from "../../../../shared-web/src/fileNames";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { CommentAttachment } from "@/commentWire.generated";
import { FileText, PaperclipIcon, X } from "@/icons/leafen";
import { HoverTip } from "../IconTipButton";
import { formatFileSize } from "../database/files";
import { uploadInTabWaitsText } from "@/lib/uploadsInTab";
import type { CommentAttachmentDraft } from "./commentAttachmentDraft";
import { CommentAttachmentSlider, CommentFileCards } from "./CommentAttachmentSlider";
import { CommentDraftPictureView } from "./CommentPictureView";
import styles from "./CommentAttachments.module.css";
import toolStyles from "./CommentTools.module.css";

/**
 * A comment field's "파일 첨부" beside its mention button. It
 * stays pressable with the comment full: files chosen past what it holds are refused with a word
 * (commentAttachmentDraft). Files chosen, the caret goes into the field they
 * go with (`onChosen`), what is typed next going there and not into the page
 * the press left it in.
 */
export function CommentAttachButton({ draft, onChosen }: { draft: CommentAttachmentDraft; onChosen?: () => void }) {
  const { t } = useTranslation("commentsPanel");
  const input = useRef<HTMLInputElement>(null);
  if (!draft.enabled) return null;
  return (
    <>
      <button type="button" className={toolStyles.tool} aria-label={t("attachments.attach")} title={t("attachments.attach")}
        data-comment-attach onMouseDown={(event) => event.preventDefault()}
        onClick={() => input.current?.click()}>
        <PaperclipIcon size="regular" aria-hidden="true" />
      </button>
      <input ref={input} type="file" multiple hidden data-comment-attach-input
        onChange={(event) => {
          const files = [...(event.currentTarget.files ?? [])];
          draft.add(files);
          event.currentTarget.value = "";
          if (files.length) onChosen?.();
        }} />
    </>
  );
}

/**
 * The files a comment being written or edited will hold, 4 under its words: the
 * pictures first, then the other files' cards — up to three one under
 * another, from four on one line that slides sideways (CommentFileCards) —
 * not cards wrapping into rows. Up to
 * three pictures show whole within 120 square, side by side 4 apart; from
 * four they are 48 squares cut to fill, on a sliding line of their own. A
 * card has its name and size, its whole name in a tip above; a picture or a
 * card has a round "×" ("파일 제거") on its corner while the pointer is on it.
 * One being edited shows the files it holds first, each a card, pictures too.
 */
export function CommentPendingAttachments({ draft, held = [], onRemoveHeld }: {
  draft: CommentAttachmentDraft;
  held?: readonly CommentAttachment[];
  onRemoveHeld?: (fileId: string) => void;
}) {
  // A picture that couldn't go up is a card, which says so where its size was;
  // so is one whose own pixels this browser can't draw (a HEIC in Chrome, say),
  // its name and size in place of a broken picture's "?", before and after it
  // is up — the comment shows it from the server once sent.
  const [undrawn, setUndrawn] = useState<ReadonlySet<string>>(() => new Set());
  const pictures = draft.items.filter((item) => item.preview && !item.failed && !undrawn.has(item.key));
  const files = [
    ...held.map((file) => ({ key: file.id, name: shownFileName(file.name), size: file.size, uploading: false, waiting: false, failed: false, remove: () => onRemoveHeld?.(file.id) })),
    ...draft.items.filter((item) => !pictures.includes(item)).map((item) => ({ key: item.key, name: shownFileName(item.name), size: item.size,
      uploading: !item.fileId && !item.failed, waiting: Boolean(item.waiting), failed: Boolean(item.failed), remove: () => draft.remove(item.key) })),
  ];
  if (files.length === 0 && pictures.length === 0) return null;
  const small = pictures.length > 3;
  const faces = pictures.map((item) => (
    <PendingPicture key={item.key} name={shownFileName(item.name)} src={item.preview ?? ""} small={small} uploading={!item.fileId}
      remove={() => draft.remove(item.key)} undrawn={() => setUndrawn((keys) => new Set(keys).add(item.key))} />
  ));
  return (
    <div className={styles.pending} data-comment-pending-attachments>
      {pictures.length === 0 ? null : small
        ? <CommentAttachmentSlider>{faces}</CommentAttachmentSlider>
        : <div className={styles.pendingPictures}>{faces}</div>}
      {files.length ? (
        <CommentFileCards>{files.map(({ key, ...file }) => <PendingFileCard key={key} {...file} />)}</CommentFileCards>
      ) : null}
    </div>
  );
}

/**
 * A picture the comment will hold, shown from its own pixels while it goes
 * up; pressed, it opens alone in the picture view (CommentDraftPictureView).
 */
function PendingPicture({ name, src, small, uploading, remove, undrawn }: {
  name: string; src: string; small: boolean; uploading: boolean; remove: () => void; undrawn: () => void;
}) {
  const { t } = useTranslation("commentsPanel");
  const [viewing, setViewing] = useState(false);
  return (
    <span className={styles.pendingPicture} data-small={small || undefined} data-uploading={uploading || undefined}
      aria-label={uploading ? t("attachments.uploading", { name: fileNameInLine(name) }) : name} data-comment-pending-item data-comment-pending-picture>
      {/* Pressed, the field keeps its caret, as the "×" does. */}
      <button type="button" className={styles.pendingPictureOpen} aria-haspopup="dialog"
        onMouseDown={(event) => event.preventDefault()} onClick={() => setViewing(true)}>
        <img src={src} alt={name} draggable={false} onError={undrawn} />
      </button>
      {viewing ? <CommentDraftPictureView name={name} src={src} onClose={() => setViewing(false)} /> : null}
      <button type="button" className={styles.pendingRemove} aria-label={t("attachments.remove")}
        onMouseDown={(event) => event.preventDefault()} onClick={remove}>
        <X size="tiny" aria-hidden="true" />
      </button>
    </span>
  );
}

/**
 * A file the comment will hold. One that couldn't go up says so where its
 * size was, and the comment waits till it is removed (commentAttachmentDraft).
 */
function PendingFileCard({ name, size, uploading, waiting, failed, remove }: {
  name: string; size: number; uploading: boolean; waiting: boolean; failed: boolean; remove: () => void;
}) {
  const { t } = useTranslation("commentsPanel");
  return (
    <span className={styles.pendingCard} data-comment-pending-item data-uploading={uploading || undefined} data-failed={failed || undefined}
      aria-label={failed ? t("attachments.uploadFailed", { name }) : uploading ? t("attachments.uploading", { name }) : name}>
      <span className={styles.chipIconBox}><FileText size="regular" aria-hidden="true" /></span>
      <span className={styles.chipText}>
        <HoverTip label={name} placement="top" className={styles.chipName} personWords>{name}</HoverTip>
        {failed
          ? <span className={`${styles.chipSize} ${styles.chipFailed}`} role="alert">{t("attachments.failed")}</span>
          : <span className={styles.chipSize} {...(waiting ? { role: "status" } : {})}>{waiting ? uploadInTabWaitsText() : formatFileSize(size)}</span>}
      </span>
      <button type="button" className={styles.pendingRemove} aria-label={t("attachments.remove")}
        onMouseDown={(event) => event.preventDefault()} onClick={remove}>
        <X size="tiny" aria-hidden="true" />
      </button>
    </span>
  );
}
