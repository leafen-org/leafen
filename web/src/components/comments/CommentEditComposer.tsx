import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { CommentAttachment } from "@/commentWire.generated";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { AtIcon, CheckCircleIcon, XCircleIcon } from "@/icons/leafen";
import { giveFocusBack } from "@/lib/focusGiveBack";
import type { TextSpan } from "@/lib/types";
import editStyles from "./CommentEditComposer.module.css";
import { CommentAttachButton, CommentPendingAttachments } from "./CommentAttachControls";
import { useCommentAttachmentDraft } from "./commentAttachmentDraft";
import type { CommentFilesStore } from "./commentFilesStore";
import { commentDraftEmpty, editedCommentSpans } from "./commentModel";
import { CommentRichField, type CommentFieldHandle } from "./CommentRichField";
import { useCommentFileDrop } from "./commentFileDrop";

/** What an edit saves besides its words: the files kept and those added. */
export type CommentEditFiles = { kept: readonly string[]; added: readonly string[]; changed: boolean };

/**
 * One's own comment being edited: its formatting and mentions stay,
 * and Enter saves it as a new comment's box sends.
 */
export function CommentEditComposer({
  draft,
  boxed = false,
  workspaceId,
  pageId,
  held = [],
  onDraft,
  onCancel,
  onSave,
  onAttachError,
  files,
  caret = true,
}: {
  draft: TextSpan[];
  /** In a block's card beside the page, open or resting: its words and tools in a box ringed while it has the focus. */
  boxed?: boolean;
  workspaceId?: string;
  pageId?: string;
  /** The files the comment holds; it holds three at most. */
  held?: readonly CommentAttachment[];
  onDraft: (value: TextSpan[]) => void;
  onCancel: () => void;
  onSave: (files: CommentEditFiles) => void;
  onAttachError?: (message: string) => void;
  /** Where the files added to it are kept as its card closes (useKeptCommentEdit). */
  files?: CommentFilesStore;
  /** Its field takes the caret as it opens. */
  caret?: boolean;
}) {
  const { t } = useTranslation(["commentsPanel", "common"]);
  const fieldRef = useRef<CommentFieldHandle>(null);
  // Its files show as the cards of a comment being written, each removable,
  // and more can be added; each goes up
  // as it is picked.
  const [kept, setKept] = useState(() => held.map((file) => file.id));
  const keptFiles = held.filter((file) => kept.includes(file.id));
  const attachments = useCommentAttachmentDraft({ workspaceId, pageId: pageId ?? "", held: kept.length, kept: files, onError: onAttachError });
  // Files dropped on it are added as picked ones, it alone of the discussion it is in taking them.
  const drop = useCommentFileDrop(attachments.enabled ? attachments.add : undefined);
  const save = () => {
    if (attachments.uploading) return;
    onSave({ kept, added: attachments.fileIds, changed: attachments.fileIds.length > 0 || kept.length !== held.length });
  };
  // The words it opened with, the comment's own: an edit whose words say
  // them again and whose files are the comment's is no change.
  const [opened] = useState(draft);
  // ✕ or Escape closes an edit at once while it changes nothing; one that
  // changes the words or the files asks first, "삭제" closing it and "취소"
  // putting the caret back in its words. A press outside
  // leaves the edit as it is.
  const cancel = () => {
    const changed = editedCommentSpans(draft, opened) !== false || attachments.items.length > 0 || kept.length !== held.length;
    if (!changed) {
      onCancel();
      return;
    }
    void confirmAction({
      message: t("commentsPanel:edit.discardConfirm"),
      confirmLabel: t("commentsPanel:edit.discard"),
      // A filled red "삭제" over an outlined "취소", as a reply's question.
      danger: "filled",
    }).then((discard) => {
      if (discard) onCancel();
      else giveFocusBack({ give: () => fieldRef.current?.focusEnd(), unlessOpened: true });
    });
  };
  const empty = commentDraftEmpty(draft) && keptFiles.length === 0 && attachments.items.length === 0;
  const withFiles = keptFiles.length > 0 || attachments.items.length > 0;
  // In its own line: the words with no box
  // around them, then 📎, @, a line, and a grey ✕ ("댓글 편집 취소") and a
  // blue ✓ ("댓글 업데이트") in filled circles — under its files when it
  // holds any.
  const actions = (
    <div className={editStyles.actions}>
      <CommentAttachButton draft={attachments} onChosen={() => fieldRef.current?.focusEnd()} />
      <button type="button" className={editStyles.tool}
        aria-label={t("commentsPanel:mention.trigger")} title={t("commentsPanel:mention.trigger")}
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => fieldRef.current?.mention()}><AtIcon size="regular" aria-hidden="true" /></button>
      <span className={editStyles.divider} aria-hidden="true" />
      <button type="button" className={`${editStyles.tool} ${editStyles.cancel}`} aria-label={t("commentsPanel:edit.cancel")}
        title={t("commentsPanel:edit.cancel")} onClick={cancel}>
        <XCircleIcon size="large" aria-hidden="true" />
      </button>
      <button type="button" className={`${editStyles.tool} ${editStyles.save}`} aria-label={t("commentsPanel:edit.save")}
        title={t("commentsPanel:edit.save")} disabled={empty || attachments.uploading}
        onClick={() => { fieldRef.current?.publish(); save(); }}>
        <CheckCircleIcon size="large" weight="fill" aria-hidden="true" />
      </button>
    </div>
  );
  return (
    <div ref={drop.ref} className={`${editStyles.wrap} ${drop.className}`} data-comment-edit-composer data-boxed={boxed || undefined}>
      <div className={editStyles.edit}>
        <div className={editStyles.field}>
          <CommentRichField
            handleRef={fieldRef}
            className={editStyles.words}
            spans={draft}
            pageId={pageId}
            attach={attachments.enabled ? attachments.add : undefined}
            autoFocus={caret}
            ariaLabel={t("commentsPanel:edit.aria")}
            onChange={onDraft}
            onSubmit={save}
            onEscape={() => { cancel(); return true; }}
          />
        </div>
        {withFiles ? null : actions}
      </div>
      {withFiles ? (
        <>
          <CommentPendingAttachments draft={attachments} held={keptFiles}
            onRemoveHeld={(fileId) => setKept((current) => current.filter((id) => id !== fileId))} />
          <div className={editStyles.foot}>{actions}</div>
        </>
      ) : null}
      {drop.veil}
    </div>
  );
}
