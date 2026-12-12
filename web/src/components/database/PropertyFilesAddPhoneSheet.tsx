import { type FormEvent, type ReactNode, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { BlockEmptyPhoneSheet } from "@/components/editor/BlockEmptyPhoneSheet";
import tabStyles from "@/components/editor/BlockEmptyPopover.module.css";
import rowStyles from "@/components/editor/BlockEmptyPhoneSheet.module.css";
import styles from "./PropertyFilesAddPhoneSheet.module.css";

type AddTab = "upload" | "link";

/**
 * A files value's "+ 파일 또는 이미지를 추가하세요" on a phone: a whole screen "파일" over
 * the "파일 속성" one, "닫기" at its head's end, its "업로드" and "링크" tabs on the
 * white row under the head, then flat white rows 28 apart — the upload's
 * blue "파일을 선택하세요" alone (no folder's button, which a phone has no folders
 * for), or the link's field "URL을 붙여넣으세요(https://...)" and its blue "링크".
 * The same screen as an empty file block's (BlockEmptyPhoneSheet), the
 * keyboard down until the field is tapped. An upload's progress and a
 * refusal show under the rows, 16 in.
 */
export function FilesAddPhoneSheet({ busy, status, error, onFiles, onLink, onClose }: {
  busy: boolean;
  status?: ReactNode;
  error: string;
  onFiles(files: readonly File[]): void;
  onLink(text: string): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["propertyCell", "blockItem"]);
  const [tab, setTab] = useState<AddTab>("upload");
  const [draft, setDraft] = useState("");
  const fileInput = useRef<HTMLInputElement>(null);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!draft.trim()) return;
    onLink(draft.trim());
    setDraft("");
  }

  const tabs = (
    <div className={tabStyles.phoneTabs} role="tablist">
      {(["upload", "link"] as const).map((id) => (
        <button key={id} type="button" role="tab" className={tabStyles.tab} aria-selected={id === tab}
          data-files-add-tab={id} onClick={() => setTab(id)}>
          {t(id === "upload" ? "filesUploadTab" : "filesLinkTab")}
        </button>
      ))}
    </div>
  );
  const notes = status || error ? (
    <div className={styles.notes}>
      {status}
      {error ? <div className={styles.error} role="alert">{error}</div> : null}
    </div>
  ) : null;

  return (
    <BlockEmptyPhoneSheet name="files" title={t("blockItem:file.label")} tabs={tabs} onClose={onClose}>
      <div className={rowStyles.form} data-files-add-window data-files-add-pane={tab}>
        {tab === "upload" ? (
          <>
            <input ref={fileInput} type="file" multiple hidden tabIndex={-1} aria-hidden="true"
              onChange={(event) => { onFiles(Array.from(event.currentTarget.files ?? [])); event.currentTarget.value = ""; }} />
            <button type="button" className={`${rowStyles.row} ${rowStyles.submit}`} disabled={busy} aria-busy={busy}
              data-files-add-upload onClick={() => fileInput.current?.click()}>
              {t(busy ? "uploading" : "blockItem:blockEmpty.chooseFile")}
            </button>
            {notes}
          </>
        ) : (
          <form className={rowStyles.form} onSubmit={submit} noValidate>
            <div className={rowStyles.row}>
              <input className={rowStyles.field} value={draft} placeholder={t("filesLinkPlaceholder")}
                aria-label={t("filesLinkPlaceholder")} data-files-add-link data-filled={draft ? "true" : undefined}
                onChange={(event) => setDraft(event.target.value)} />
            </div>
            <button type="submit" className={`${rowStyles.row} ${rowStyles.submit}`}>{t("filesLinkSubmit")}</button>
            {notes}
          </form>
        )}
      </div>
    </BlockEmptyPhoneSheet>
  );
}
