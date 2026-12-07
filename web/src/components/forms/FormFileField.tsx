import { createContext, useContext, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { FileUploadIcon, X } from "@/icons/leafen";
import { newId } from "@/lib/ids";
import styles from "./FormSurface.module.css";
import { uploadRefusalReason } from "@/lib/uploadRefusal";

export type FormFileAnswer = { fileId: string; name: string; size: number };

/** At most this many files in one answer, as Notion's ("파일 제한: 20."). */
export const FORM_FILE_LIMIT = 20;
/** What one file may weigh, as Notion's ("크기 제한: 100MB."); over a request's size it goes up in parts. */
const FORM_FILE_BYTES = 100 * 1024 * 1024;

/**
 * A form's file questions, each settling its files before the answer goes
 * (settleFormFiles): it waits for those still going up and sends again those
 * that failed, and says whether none is left out.
 */
export type FormFileUploads = Map<string, () => Promise<boolean>>;
export const FormFileUploadsContext = createContext<FormFileUploads | null>(null);

/** Settles every file question of a form; whether all their files went up. */
export async function settleFormFiles(uploads: FormFileUploads): Promise<boolean> {
  return (await Promise.all([...uploads.values()].map((settle) => settle()))).every(Boolean);
}

function formFileAnswers(value: unknown): FormFileAnswer[] {
  return Array.isArray(value) ? value.filter((item): item is FormFileAnswer =>
    Boolean(item) && typeof item === "object" && typeof (item as FormFileAnswer).fileId === "string") : [];
}

/**
 * A file question as Notion's form asks it (seen 2026-11-02): a grey bar,
 * "[📄 업로드]" and what it may take, its size limit and at most 20 files; each
 * file chosen goes up at once and is listed by name with × to take it out.
 * Files chosen past the 20 are refused together, none of them added, and it
 * says so; the button stays pressable with 20 in, as Notion's (seen
 * 2026-11-29 in Chrome in two tabs: 21 chosen at once, or 2 with 19 in, added
 * none, "이 질문에 대한 최대 파일 수에 도달했습니다."; 1 with 19 in made 20).
 * Without a way to send (the builder's preview), the button does nothing.
 * A file the server refused stays listed, marked, with why, until it is sent
 * again as the answer goes or taken out with ×: the answer waits for files
 * still going up and goes only with every chosen file in (2026-12-05: a
 * public form's photos refused for a moment left its answers sent without
 * them, nothing saying so).
 */
export function FormFileField({ id, label, value, disabled, upload, onChange }: {
  id: string;
  label: string;
  value: unknown;
  disabled: boolean;
  upload?: (file: File, requestId: string) => Promise<FormFileAnswer>;
  onChange: (value: FormFileAnswer[]) => void;
}) {
  const { t } = useTranslation("formView");
  const input = useRef<HTMLInputElement>(null);
  const [sending, setSending] = useState(0);
  const [failed, setFailed] = useState("");
  const [refused, setRefused] = useState<{ key: string; file: File }[]>([]);
  const files = formFileAnswers(value);
  const latest = useRef(files); latest.current = files;
  const refusedNow = useRef(refused); refusedNow.current = refused;
  const going = useRef(new Set<Promise<void>>());
  const sendOne = async (file: File) => {
    setSending((count) => count + 1);
    try {
      const sent = await upload!(file, newId());
      latest.current = [...latest.current, { fileId: sent.fileId, name: sent.name, size: sent.size }];
      onChange(latest.current);
      return true;
    } catch (error) {
      setFailed(uploadRefusalReason(error) ?? t("fileUploadFailed", { name: file.name }));
      return false;
    } finally {
      setSending((count) => count - 1);
    }
  };
  const keepRefused = (next: { key: string; file: File }[]) => { refusedNow.current = next; setRefused(next); };
  const choose = (chosen: FileList | null) => {
    if (!chosen || !upload) return;
    setFailed("");
    if (latest.current.length + refusedNow.current.length + chosen.length > FORM_FILE_LIMIT) {
      setFailed(t("tooManyFiles", { count: FORM_FILE_LIMIT }));
      return;
    }
    const run = (async () => {
      for (const file of Array.from(chosen)) {
        if (file.size > FORM_FILE_BYTES) { setFailed(t("fileTooLarge", { name: file.name })); continue; }
        if (!await sendOne(file)) keepRefused([...refusedNow.current, { key: newId(), file }]);
      }
    })();
    going.current.add(run);
    void run.finally(() => going.current.delete(run));
  };
  // As the answer goes: the files still going up, then those refused sent again.
  const uploads = useContext(FormFileUploadsContext);
  const settle = async () => {
    while (going.current.size) await Promise.all([...going.current]);
    const left: { key: string; file: File }[] = [];
    for (const entry of refusedNow.current) if (!await sendOne(entry.file)) left.push(entry);
    if (!left.length) setFailed("");
    keepRefused(left);
    return left.length === 0;
  };
  const settleNow = useRef(settle); settleNow.current = settle;
  useEffect(() => {
    if (!uploads) return;
    const settleLatest = () => settleNow.current();
    uploads.set(id, settleLatest);
    return () => { if (uploads.get(id) === settleLatest) uploads.delete(id); };
  }, [id, uploads]);
  return (
    <span className={styles.fileAnswer} data-form-answer={id}>
      <span className={styles.fileBar}>
        <button id={`form-answer-${id}`} type="button" className={styles.fileUpload} aria-label={t("uploadFilesFor", { label })}
          disabled={disabled || !upload || sending > 0} data-form-file-upload
          onClick={() => input.current?.click()}>
          <FileUploadMark />{sending ? t("uploadingFiles") : t("uploadFiles")}
        </button>
        <span className={styles.fileLimits}>{t("fileLimits", { size: 100, count: FORM_FILE_LIMIT })}</span>
        <input ref={input} type="file" multiple hidden tabIndex={-1} onChange={(event) => {
          choose(event.currentTarget.files); event.currentTarget.value = "";
        }} />
      </span>
      {files.length || refused.length ? <span className={styles.fileList}>
        {files.map((file) => <span key={file.fileId} className={styles.fileChip} data-form-file={file.fileId}>
          <span>{file.name}</span>
          <button type="button" aria-label={t("removeFile", { name: file.name })} disabled={disabled}
            onClick={() => onChange(latest.current.filter((candidate) => candidate.fileId !== file.fileId))}>
            <X size="tiny" aria-hidden="true" />
          </button>
        </span>)}
        {refused.map(({ key, file }) => <span key={key} className={styles.fileChip} data-form-file-refused>
          <span>{file.name}</span>
          <button type="button" aria-label={t("removeFile", { name: file.name })} disabled={disabled}
            onClick={() => keepRefused(refusedNow.current.filter((entry) => entry.key !== key))}>
            <X size="tiny" aria-hidden="true" />
          </button>
        </span>)}
      </span> : null}
      {failed ? <span className={styles.fileFailed} role="alert">{failed}</span> : null}
    </span>
  );
}

/**
 * A file question's "업로드" mark, in the builder and for its respondent: a page with an arrow up 20 tall in its own
 * 11.75 width, as Notion's (seen 2026-11-24 in two tabs).
 */
export function FileUploadMark() {
  return <FileUploadIcon size="regular" trim glyphWidth={9.4} aria-hidden="true" />;
}
