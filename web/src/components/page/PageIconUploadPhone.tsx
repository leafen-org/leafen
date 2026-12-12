import { type FormEvent, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { readImageLink } from "./pageIconImageLink";
import styles from "./PageIconUploadPhone.module.css";

/** The phone's upload tab's own layout, over the desk's (PageIconPicker.module.css's .uploadPanel). */
export const pageIconUploadPhone = { panel: styles.panel };

/**
 * The page icon's "업로드" tab on a phone, under its "이미지 업로드": where a desk
 * pastes a picture or a link with ⌘V, a phone has no such key, so the tab
 * gives a link field instead — "또는" between two short lines, the field
 * across the tab, and a blue "다음" across it 16 under, faint until something
 * is typed. "다음" with an image's address shows it as a picked picture is
 * (PageIconUploadPanel) once a picture is read from it (readImageLink); with
 * anything else a red line under the field says no image is there, the field
 * keeping what was typed.
 */
export function PageIconLinkStart({ afterUpload, onNext }: {
  /** Whether "이미지 업로드" stands over it, "또는" then between them. */
  afterUpload: boolean;
  onNext(link: string): void;
}) {
  const { t } = useTranslation("emojiPicker");
  const [draft, setDraft] = useState("");
  const [refused, setRefused] = useState(false);
  const reading = useRef<AbortController | null>(null);
  const typed = draft.trim();
  useEffect(() => () => reading.current?.abort(), []);

  function next(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!typed) return;
    reading.current?.abort();
    const controller = new AbortController();
    reading.current = controller;
    void readImageLink(typed, controller.signal).then((link) => {
      if (controller.signal.aborted) return;
      reading.current = null;
      if (link) onNext(link);
      else setRefused(true);
    });
  }

  return (
    <>
      {afterUpload ? (
        <div className={styles.or} aria-hidden="true"><span />{t("custom.link.or")}<span /></div>
      ) : null}
      <form className={styles.form} onSubmit={next} noValidate>
        <div className={styles.field}>
          <input value={draft} placeholder={t("custom.link.placeholder")} aria-label={t("custom.link.placeholder")}
            data-icon-link data-filled={draft ? "true" : undefined}
            onChange={(event) => { reading.current?.abort(); setDraft(event.target.value); setRefused(false); }} />
        </div>
        {refused ? <div className={styles.refused} role="alert">{t("custom.link.noImage")}</div> : null}
        <button type="submit" className={styles.next} aria-disabled={typed ? undefined : "true"} data-icon-link-next>
          {t("custom.link.next")}
        </button>
      </form>
    </>
  );
}

/**
 * A picked picture's "저장" and "뒤로" on a phone: the blue "저장"
 * across the tab 16 under the preview, "뒤로" in grey words in the middle 8
 * under it — and no "워크스페이스 이모지 라이브러리에 추가": a phone
 * offers no adding to the workspace's emoji.
 */
export function PageIconPickedPhoneActions({ saving, saveDisabled, onSave, onBack }: {
  saving: boolean;
  saveDisabled: boolean;
  onSave(): void;
  onBack(): void;
}) {
  const { t } = useTranslation("emojiPicker");
  return (
    <div className={styles.actions}>
      <button type="button" className={styles.next} disabled={saveDisabled} aria-busy={saving} data-icon-save onClick={onSave}>{t("custom.add.save")}</button>
      <button type="button" className={styles.back} data-icon-back onClick={onBack}>{t("custom.back")}</button>
    </div>
  );
}
