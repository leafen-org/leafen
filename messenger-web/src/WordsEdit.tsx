// A file of words edited where it stands, as Slack's "코드조각 편집": its
// title and its kind (유형), its words in a fixed face with each line
// numbered, whether long lines wrap, and 취소 · 변경사항 저장. The words are
// read whole first; what is saved takes their place in every message the
// file is on.
import { useEffect, useState } from "react";

import { acted } from "./act";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { SelectField } from "./SelectField";
import { SNIPPET_TYPES } from "./snippetTypes";
import type { Words } from "./words";

/** A file's words, read to their end (files.info gives them in parts) while
 * alive says the window is open, and the kind they are read as; the
 * refusal's code for none. Only a file the server says may be edited whole
 * is read past its first part: a longer one says why at once. */
export async function readWords(file: string, alive: () => boolean): Promise<{ words: string; kind: string } | { why: string }> {
  let words = "";
  for (let from = 0; ; ) {
    const answer = await callMethod("files.info", { file, content: "true", content_from: String(from) });
    if (!answer.ok) return { why: answer.error };
    const read = answer.file as { content?: string; content_next?: number; filetype?: string; editable?: boolean; size?: number };
    if (!read.editable) return { why: (read.size ?? 0) > MOST_WORDS ? "file_too_large" : "not_text" };
    if (read.content === undefined) return { why: "not_text" };
    words += read.content;
    if (!read.content_next) return { words, kind: read.filetype === "text" || !read.filetype ? "txt" : read.filetype };
    if (!alive()) return { why: "" };
    from = read.content_next;
  }
}

/** The most a file of words holds to be edited here, in bytes, as files.edit takes it. */
const MOST_WORDS = 1 << 20;

export function WordsEdit({ t, file, onClose }: { t: Words; file: ShownFile; onClose: () => void }) {
  const [title, setTitle] = useState(file.title || file.name);
  const [words, setWords] = useState<string | null>(null);
  // The kind its words are read as, and the one they were.
  const [kind, setKind] = useState({ now: "", was: "" });
  const [wrap, setWrap] = useState(false);
  const [why, setWhy] = useState("");
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    let live = true;
    void readWords(file.id, () => live).then((read) => live && ("words" in read ? (setWords(read.words), setKind({ now: read.kind, was: read.kind })) : setWhy(read.why)));
    return () => void (live = false);
  }, [file.id]);
  const save = async () => {
    if (words === null || saving) return;
    setSaving(true);
    const answer = await acted("files.edit", { file: file.id, title: title.trim() || file.name, content: words, ...(kind.now !== kind.was ? { filetype: kind.now } : {}) });
    setSaving(false);
    if (answer.ok) onClose();
  };
  const lines = (words ?? "").split("\n").length;
  const kinds = [{ value: "txt", label: t("snippetPlain") }, ...SNIPPET_TYPES.map(([label, ending]) => ({ value: ending, label }))];
  if (kind.now && !kinds.some((one) => one.value === kind.now)) kinds.push({ value: kind.now, label: kind.now.toUpperCase() });
  return (
    <Over onClose={onClose}>
      <form className="m-modal m-words-edit" role="dialog" tabIndex={-1} aria-label={t("wordsEdit")} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), void save())}>
        <div className="m-dialog-head">
          <h2>{t("wordsEdit")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-words-edit-body">
          <div className="m-snippet-top">
            <label className="m-snippet-title">
              <span>{t("wordsTitle")}</span>
              <input value={title} maxLength={255} onChange={(event) => setTitle(event.target.value)} />
            </label>
            <div className="m-snippet-kind">
              <span>{t("snippetKind")}</span>
              <SelectField label={t("snippetKind")} value={kind.now} search disabled={words === null} options={kinds} onChange={(now) => setKind({ ...kind, now })} />
            </div>
          </div>
          <span className="m-words-edit-label">{t("wordsContent")}</span>
          {why ? (
            <p className="m-field-error" role="alert">{whyWords(t, why)}</p>
          ) : (
            <div className="m-words-edit-field" data-wraps={wrap || undefined} aria-busy={words === null}>
              <ol aria-hidden="true">{Array.from({ length: lines }, (_, line) => <li key={line}>{line + 1}</li>)}</ol>
              <textarea value={words ?? ""} rows={Math.max(10, lines)} disabled={words === null} aria-label={t("wordsContent")}
                autoFocus spellCheck={false} wrap={wrap ? "soft" : "off"} onChange={(event) => setWords(event.target.value)}
                onKeyDown={(event) => event.key === "Escape" && (event.preventDefault(), event.stopPropagation(), event.currentTarget.closest<HTMLElement>("[role=dialog]")?.focus())} />
            </div>
          )}
          <div className="m-snippet-under">
            <label className="m-words-edit-wrap"><input type="checkbox" checked={wrap} onChange={() => setWrap(!wrap)} /> {t("wordsWrap")}</label>
            <span>{t("snippetEscHint")}</span>
          </div>
        </div>
        <div className="m-dialog-foot">
          <button type="button" className="m-outline" onClick={onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={words === null || saving}>{t("saveChanges")}</button>
        </div>
      </form>
    </Over>
  );
}
