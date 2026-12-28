import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { ImageIcon, ReplaceIcon } from "@/icons/leafen";
import { loadSession } from "@/lib/authSessionStore";
import { createWorkspaceCustomEmoji, renameWorkspaceCustomEmoji, type WorkspaceCustomEmoji } from "@/lib/customEmoji";
import { emojiNameOfFile } from "@/lib/customEmojiName";
import { fieldEscape } from "@/lib/fieldKeyBoundary";
import { useWorkspaceFileUrl } from "@/lib/fileUrls";
import { newId } from "@/lib/ids";
import { useWaitingNote } from "@/lib/pendingChoice";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { PopoverLayer } from "@/lib/popoverLayer";
import { useOptionalProductToast } from "@/lib/productToast";
import { userErrorText, writeUncertainMark } from "@/lib/settingsErrors";
import { uploadWorkspaceFile, type WorkspaceFileTarget } from "@/lib/storage";
import { useSendAgainWhenAnswered } from "@/lib/uncertainWrites";
import { uploadRefusalReason } from "@/lib/uploadRefusal";
import { nativeWorkspaceFileLocator } from "@/lib/workspaceFileTransport";
import { CustomEmojiNameField, customEmojiNameTaken, useCustomEmojiNameProblem } from "./CustomEmojiNameField";
import styles from "./CustomEmojiAddDialog.module.css";

/** A picked picture under "미리 보기", on white and on black. */
export function CustomEmojiPreview({ src, large, onReplace, onBroken }: { src: string; large?: boolean; onReplace?: () => void; onBroken?: () => void }) {
  const { t } = useTranslation("emojiPicker");
  return (
    <div className={styles.preview} data-large={large ? "true" : undefined} data-custom-emoji-preview>
      <div className={styles.previewLabel}>{t("custom.add.preview")}</div>
      <div className={styles.previewPair}>
        <img src={src} alt="" onError={onBroken} />
        <img src={src} alt="" />
      </div>
      {onReplace ? (
        <button type="button" className={styles.replace} onClick={onReplace}>
          <ReplaceIcon size="tiny" aria-hidden="true" />{t("custom.add.replace")}
        </button>
      ) : null}
    </div>
  );
}

/**
 * "사용자 지정 이모지 추가": hung under
 * the "+" or "추가" that opened it (over it where there is no room below), a
 * line saying everyone in the workspace can use it, "이미지 업로드" — the
 * picked picture then shows on the screen's ground first, then the other
 * (white then black in light, black then white in dark), with "바꾸기" — and the
 * emoji's name, one made of its file's to start with, the caret in it, with why
 * it can't be the emoji's under it as it is typed; "취소" at the left, "저장" at
 * the right, dim until it can. Saved, the emoji joins the workspace's own.
 * Given an emoji, it is "사용자 지정 이모지 편집" for it, as settings' "⋯ ›
 * 편집" opens it: its picture, "바꾸기", its name.
 */
export function CustomEmojiAddDialog({ anchor, uploadTarget, editing, returnsFocus = true, onAdded, onClose }: {
  anchor: HTMLElement;
  uploadTarget: WorkspaceFileTarget;
  editing?: WorkspaceCustomEmoji;
  /** Whether it gives the focus back to `anchor` as it closes; settings › 이모지's add window doesn't (EmojiSettingsSection). */
  returnsFocus?: boolean;
  onAdded: (emoji: WorkspaceCustomEmoji) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation("emojiPicker");
  const toast = useOptionalProductToast();
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState("");
  const [name, setName] = useState(editing?.name ?? "");
  const current = useWorkspaceFileUrl(editing ? nativeWorkspaceFileLocator(editing.fileId) : "", ["data:image/"]);
  const shown = preview || current || "";
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [taken, setTaken] = useState("");
  const read = useCustomEmojiNameProblem(uploadTarget.workspaceId, name, editing);
  const problem = read || (taken && taken === name.trim() ? "taken" : "");
  // A file no picture can be drawn from isn't kept as an emoji.
  const [broken, setBroken] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const abortRef = useRef<AbortController | null>(null);
  const sendAgain = useSendAgainWhenAnswered();
  // The name a file gave, replaced by the next file's unless it was edited.
  const fileNameRef = useRef("");
  // Closed, the focus goes back to what opened it: a settings row's "⋯",
  // whose menu row "편집" is gone by then (2026-11-07: a save left it on the
  // next row's "⋯").
  const anchorRef = useRef(anchor);
  anchorRef.current = anchor;
  const place = usePopoverPlacement(ref, (size, viewport) => placeAround(popoverRectOf(anchor)!, size, viewport,
    { gap: 0, minHeight: 0 }), [anchor], undefined,
    { kind: "picker", onEscape: onClose, onOutsidePress: onClose, inside: () => [anchor], initialFocus: nameRef, returnFocusRef: anchorRef,
      restoreFocus: returnsFocus });

  useEffect(() => () => abortRef.current?.abort(), []);
  useEffect(() => {
    if (!file) {
      setPreview("");
      return;
    }
    const url = URL.createObjectURL(file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);

  function chooseFile(next: File) {
    const fileName = emojiNameOfFile(next);
    const lastFileName = fileNameRef.current;
    setFile(next);
    setName((current) => !current.trim() || current === lastFileName ? fileName : current);
    fileNameRef.current = fileName;
    setError("");
    setBroken(false);
  }

  const making = useRef<{ file: File; name: string; fileId: string; requestId: string } | null>(null);
  // Something to save: a new emoji's picture and name, or an emoji's changed
  // picture or name — "저장" stays dim until then.
  const changed = Boolean(name.trim()) && (editing ? Boolean(file) || name.trim() !== editing.name : Boolean(file));
  // Its file goes up and the emoji is made as other writes are: ten seconds
  // without the server's answer, the window says so (lib/storage.ts waits).
  const waitingNote = useWaitingNote(saving);

  async function save() {
    const session = loadSession();
    const workspaceId = uploadTarget.workspaceId;
    const trimmed = name.trim();
    if (!changed || problem || !session || !workspaceId || saving || broken) return;
    const controller = new AbortController();
    abortRef.current = controller;
    setSaving(true);
    setError("");
    try {
      // The same emoji asked for again (a make that went without the server's
      // answer, then pressed again) goes with the same request and file, so
      // the server, which names it by its request, makes it once
      // (lib/uncertainWrites.ts; 2026-11-06).
      const again = !editing && file && making.current?.file === file && making.current.name === trimmed ? making.current : null;
      const uploaded = again ? { fileId: again.fileId }
        : file ? await uploadWorkspaceFile(file, "icons", uploadTarget, { signal: controller.signal }) : null;
      if (!editing && file && uploaded) making.current = { file, name: trimmed, fileId: uploaded.fileId, requestId: again?.requestId ?? newId() };
      const emoji = editing ? await renameWorkspaceCustomEmoji(session, workspaceId, editing.id, {
        baseRevision: editing.revision,
        name: Array.from(trimmed).slice(0, 100).join(""),
        ...(uploaded ? { fileId: uploaded.fileId } : {}),
        signal: controller.signal,
      }) : await createWorkspaceCustomEmoji(session, workspaceId, {
        fileId: uploaded!.fileId,
        name: Array.from(trimmed).slice(0, 100).join(""),
        requestId: making.current!.requestId,
        signal: controller.signal,
      });
      if (controller.signal.aborted) return;
      // Said wherever it was added from.
      toast?.notify(t(editing ? "custom.edited" : "custom.added", { name: emoji.name }));
      onAdded(emoji);
    } catch (error) {
      if (controller.signal.aborted) return;
      if (customEmojiNameTaken(error)) {
        setTaken(trimmed);
        setSaving(false);
        return;
      }
      // A new emoji's make that went unanswered is sent again once the
      // server answers, and the window ends as answered; meanwhile it says so.
      const waiting = !editing && sendAgain(error, () => save());
      setError(waiting ? userErrorText(error, t("custom.uploadFailed"), true) : uploadRefusalReason(error) ?? t("custom.uploadFailed"));
      setSaving(false);
    }
  }

  return (
    <PopoverLayer><div ref={ref} className={styles.dialog} role="dialog" aria-label={t(editing ? "custom.edit.title" : "custom.add.title")} data-custom-emoji-add
      style={popoverPlacementStyle(place)}
      onKeyDown={(event) => {
        if (!fieldEscape(event)) return;
        event.preventDefault();
        event.stopPropagation();
        onClose();
      }}>
      <div className={styles.title}>{t(editing ? "custom.edit.title" : "custom.add.title")}</div>
      <p className={styles.hint}>{t("custom.add.hint")}</p>
      {shown ? (
        <CustomEmojiPreview src={shown} onReplace={() => fileRef.current?.click()} onBroken={() => {
          setBroken(true);
          setError(t("custom.add.unreadable"));
        }} />
      ) : (
        <div className={styles.drop}>
          <button type="button" className={styles.upload} onClick={() => fileRef.current?.click()} data-custom-emoji-upload>
            <ImageIcon size="regular" aria-hidden="true" />{t("custom.add.upload")}
          </button>
        </div>
      )}
      <input ref={fileRef} type="file" accept="image/*" hidden data-custom-emoji-file
        onChange={(event) => {
          const next = event.target.files?.[0];
          if (next?.type.startsWith("image/")) chooseFile(next);
          event.target.value = "";
        }} />
      {/* Enter in the name saves nothing: the emoji is made by "저장" alone, so a key meant to end the name keeps
          the window, the caret in its name. */}
      <CustomEmojiNameField inputRef={nameRef} value={name} problem={problem} autoFocus onChange={setName} />
      {error ? <div className={styles.error} role="alert" {...writeUncertainMark(error)}>{error}</div>
        : waitingNote ? <div className={styles.error} role="status" data-write-uncertain="">{waitingNote}</div> : null}
      <div className={styles.actions}>
        <button type="button" className={styles.cancel} onClick={onClose}>{t("custom.add.cancel")}</button>
        <button type="button" className={styles.save} disabled={!changed || Boolean(problem) || saving || broken} aria-busy={saving}
          onClick={() => void save()}>{t("custom.add.save")}</button>
      </div>
    </div></PopoverLayer>
  );
}
