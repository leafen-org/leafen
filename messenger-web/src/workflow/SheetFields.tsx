// The fields of a step that adds a row to an office sheet ("스프레드시트에
// 행 추가"): the spreadsheet, among those of the drive the builder may
// change (workflows.sheets.list), found by its name; which of its sheets;
// and what goes under each column its first row names, the run's values in
// their places. Read as the builder is; the run writes as who published it.
import { useEffect, useState } from "react";

import { callMethod } from "../api";
import { refusalWords } from "../FailedLine";
import { useSoon } from "../readFiles";
import { useKnown } from "./context";
import { VarText } from "./Variables";
import "./sheets.css";

type SheetFile = { id: string; name: string };
type SheetTab = { name: string; columns: string[] };

/** The spreadsheet: its name once chosen, else a search of those the builder may change. */
export function SheetFilePick(props: { label: string; file: string; name: string; onPick: (file: string, name: string) => void }) {
  const { t } = useKnown();
  const [find, setFind] = useState("");
  const [open, setOpen] = useState(!props.file);
  const asked = useSoon(find.trim());
  const [found, setFound] = useState<{ files?: SheetFile[]; incomplete?: boolean; why?: string }>({});
  useEffect(() => {
    if (!open) return;
    let live = true;
    void callMethod("workflows.sheets.list", { query: asked }).then((answer) => {
      if (!live) return;
      if (answer.ok) setFound({ files: answer.files as SheetFile[], incomplete: answer.incomplete === true });
      else setFound({ why: answer.error });
    });
    return () => void (live = false);
  }, [asked, open]);
  if (!open) {
    return (
      <div className="m-wf-row">
        <input readOnly value={props.name || props.file} aria-label={props.label} />
        <button type="button" className="m-plain" onClick={() => setOpen(true)}>{t("wfChangeSheet")}</button>
      </div>
    );
  }
  return (
    <div className="m-wf-sheet-pick">
      <input autoFocus value={find} placeholder={t("wfFindSheet")} aria-label={props.label} onChange={(event) => setFind(event.target.value)} />
      <div role="listbox" aria-label={props.label}>
        {found.files?.map((one) => (
          <button key={one.id} type="button" role="option" aria-selected={one.id === props.file} onClick={() => (props.onPick(one.id, one.name), setOpen(false))}>{one.name}</button>
        ))}
        {/* Not every spreadsheet was looked at: what is shown, or none, isn't all there is, and more of the name finds the rest. */}
        {found.incomplete ? <p className="m-dim">{t("wfMoreSheets")}</p> : found.files?.length === 0 && <p className="m-dim">{t("wfNoSheets")}</p>}
        {found.why && <p className="m-dim" role="alert">{t("wfSheetsUnread")}</p>}
      </div>
    </div>
  );
}

// A spreadsheet's sheets, read as a step's fields ask for them.
function useTabs(file: string) {
  const [read, setRead] = useState<{ file?: string; tabs?: SheetTab[]; why?: string }>({});
  useEffect(() => {
    if (!file) return;
    let live = true;
    void callMethod("workflows.sheets.info", { file }).then((answer) => {
      if (!live) return;
      if (answer.ok) setRead({ file, tabs: answer.sheets as SheetTab[] });
      else setRead({ file, why: answer.error });
    });
    return () => void (live = false);
  }, [file]);
  return read.file === file ? read : {};
}

/** Which of the spreadsheet's sheets the row goes to. */
export function SheetTabPick(props: { label: string; file: string; sheet: string; onPick: (sheet: string) => void }) {
  const { t } = useKnown();
  const read = useTabs(props.file);
  if (!props.file) return <p className="m-dim">{t("wfPickSheetFirst")}</p>;
  if (read.why) return <p className="m-dim" role="alert">{refusalWords(t, read.why) || t("wfSheetsUnread")}</p>;
  if (!read.tabs) return <p className="m-dim">{t("loadingWord")}</p>;
  return (
    <select value={props.sheet} aria-label={props.label} onChange={(event) => props.onPick(event.target.value)}>
      {!props.sheet && <option value="">{t("choosePlaceholder")}</option>}
      {read.tabs.map((one) => <option key={one.name} value={one.name}>{one.name}</option>)}
    </select>
  );
}

/** What goes under each column the sheet's first row names. */
export function SheetCells(props: { file: string; sheet: string; value: Record<string, string>; onChange: (cells: Record<string, string>) => void }) {
  const { t } = useKnown();
  const read = useTabs(props.file);
  if (!props.file || !props.sheet) return <p className="m-dim">{t("wfPickSheetFirst")}</p>;
  if (read.why) return <p className="m-dim" role="alert">{refusalWords(t, read.why) || t("wfSheetsUnread")}</p>;
  if (!read.tabs) return <p className="m-dim">{t("loadingWord")}</p>;
  const columns = read.tabs.find((one) => one.name === props.sheet)?.columns ?? [];
  if (columns.length === 0) return <p className="m-dim">{t("wfSheetNoColumns")}</p>;
  const set = (column: string, words: string) => {
    const next = { ...props.value };
    if (words) next[column] = words;
    else delete next[column];
    props.onChange(next);
  };
  return (
    <div className="m-wf-cells">
      {columns.map((column) => (
        <div key={column} className="m-wf-field">
          <span>{column}</span>
          <VarText label={column} value={props.value[column] ?? ""} onChange={(words) => set(column, words)} />
        </div>
      ))}
    </div>
  );
}
