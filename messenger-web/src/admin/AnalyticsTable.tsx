// An analytics table, whatever its lines are of: its use over the usual days,
// last month or days chosen, the columns picked in a window of their own (kept
// on this browser), narrowed by its filters, sorted by any column, found by
// name and saved as CSV. The CSV is saved at once, not sent later.
import { useEffect, useMemo, useState, type ReactNode } from "react";

import { callMethod } from "./adminCalls";
import { whyWords } from "../FailedLine";
import { ReadEnd } from "../ReadEnd";
import { saveAsCsv } from "../saveAsFile";
import * as I from "../icons";
import { listed } from "../namesSaid";
import { formatNumber, type Word, type Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { DataLine } from "./Analytics";
import { PeriodField, periodArgs, usePeriod } from "./Period";
import { FilterGroup, TableFilter } from "./TableTools";

export type Row = Record<string, string | number | boolean | string[] | null | undefined>;
// label: a column named by the organization itself, in place of a word.
export type Column = { id: string; word: Word; label?: string; kind: "text" | "number" | "percent" | "change" | "date" | "day" | "word" | "places"; group: "basics" | "activity" | "profile"; words?: Record<string, Word> };
/** A filter's group: the lines it keeps, by the choices ticked — none keeps all. */
export type Narrow = { id: string; title: Word; choices: [string, string][]; keeps: (row: Row, chosen: Set<string>) => boolean };

/** What one table is of: where it reads its lines, by which field and which ID, and how it says them. */
export type TableSpec = {
  kind: string;
  method: string;
  field: string;
  id: string;
  title: Word;
  count: Word;
  find: Word;
  columns: Column[];
  // Those the answer itself names, after the rest.
  more?: (t: Words, answer: Record<string, unknown>) => Column[];
  first: string[];
  days: 28 | 30;
  month?: boolean;
  nameWord?: Word;
  nameOf: (row: Row) => string;
  // What stands under the data's day, by what was read.
  note?: (t: Words, answer: Record<string, unknown>) => ReactNode;
  // What stands at the band's end before the period.
  aside?: (t: Words) => ReactNode;
  // What its filters keep at first, by group.
  starts?: Record<string, string[]>;
  filters?: (t: Words, places: { id: string; name: string }[]) => Narrow[];
  empty?: Word;
};

const nameOf = (t: Words, column: Column) => column.label ?? t(column.word);
const GROUPS = [["basics", "anBasics"], ["activity", "anActivity"], ["profile", "anProfileFields"]] as const;

const RIGHT = new Set(["number", "percent", "change"]);

// How many lines are drawn at first, and more as the reader comes to their end.
const DRAWN = 200;

/** The columns window: every column by its group, found by name, picked or not. */
function ColumnEditor({ t, columns, chosen, first, onDone }: { t: Words; columns: Column[]; chosen: string[]; first: string[]; onDone: (chosen: string[]) => void }) {
  const [picked, setPicked] = useState(chosen);
  const [find, setFind] = useState("");
  const shown = columns.filter((one) => nameOf(t, one).toLowerCase().includes(find.trim().toLowerCase()));
  return (
    <div className="m-modal-back" role="presentation" onClick={() => onDone(picked)}>
      <div className="m-modal m-analytics-columns" role="dialog" aria-label={t("anColumns")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("anColumns")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => onDone(picked)}><I.Close size={18} /></button>
        </div>
        <div className="m-analytics-columns-bar">
          <button type="button" className="m-marker-link" onClick={() => setPicked(columns.map((one) => one.id))}>{t("anSelectAll")}</button>
          <span aria-hidden="true">|</span>
          <button type="button" className="m-marker-link" onClick={() => setPicked(first)}>{t("anResetColumns")}</button>
          <input value={find} placeholder={t("anFilterColumns")} aria-label={t("anFilterColumns")} onChange={(event) => setFind(event.target.value)} />
        </div>
        <div className="m-analytics-columns-list">
          {GROUPS.filter(([group]) => columns.some((one) => one.group === group)).map(([group, title]) => (
            <fieldset key={group}>
              <legend>{t(title)}</legend>
              {shown.filter((one) => one.group === group).map((one) => (
                <label key={one.id}>
                  <input type="checkbox" checked={picked.includes(one.id)}
                    onChange={(event) => setPicked((now) => (event.target.checked ? [...now, one.id] : now.filter((id) => id !== one.id)))} />
                  {nameOf(t, one)}
                </label>
              ))}
            </fieldset>
          ))}
        </div>
        <div className="m-dialog-foot">
          <span className="m-dim">{t("anColumnsChosen", { count: picked.length })}</span>
          <button type="button" className="m-outline" onClick={() => onDone(picked)}>{t("anDone")}</button>
        </div>
      </div>
    </div>
  );
}

export function AnalyticsTable(props: AdminShared & { spec: TableSpec }) {
  const { t, language, spec } = props;
  const keyName = `messenger.analytics.${spec.kind}`;
  const [chosen, setChosen] = useState<string[]>(() => JSON.parse(localStorage.getItem(keyName) ?? "null") ?? spec.first);
  const [editing, setEditing] = useState(false);
  const [period, setPeriod] = usePeriod();
  const [find, setFind] = useState("");
  const starts = () => Object.fromEntries(Object.entries(spec.starts ?? {}).map(([id, chosen]) => [id, new Set(chosen)]));
  const [narrowed, setNarrowed] = useState<Record<string, Set<string>>>(starts);
  const [sort, setSort] = useState<{ by: string; down: boolean }>({ by: "name", down: false });
  const [read, setRead] = useState<{ date: string; updated: number; rows: Row[]; answer: Record<string, unknown> } | null>(null);
  const [why, setWhy] = useState("");
  const asked = periodArgs(period);
  useEffect(() => {
    let stale = false;
    setRead(null);
    void callMethod(spec.method, asked).then((answer) => {
      if (stale) return;
      if (!answer.ok) return setWhy(whyWords(t, answer.error));
      setWhy("");
      setRead({ date: String(answer.date), updated: Number(answer.updated), rows: (answer[spec.field] as Row[]) ?? [], answer });
    });
    return () => void (stale = true);
  }, [spec.method, asked.from, asked.to]);
  const places = (read?.answer.workspaces as { id: string; name: string }[] | undefined) ?? [];
  const placeNames = Object.fromEntries(places.map((one) => [one.id, one.name]));
  // A day is said as the reader's language says one, and as 2026-12-20 in the file for a spreadsheet to read.
  const dateOf = (seconds: number, filed: boolean) =>
    new Intl.DateTimeFormat(filed ? "sv-SE" : language, { dateStyle: filed ? "short" : "medium", timeZone: "UTC" }).format(new Date(seconds * 1000));
  const cell = (row: Row, column: Column, filed = false): string => {
    const value = row[column.id];
    if (value === undefined || value === null || value === "" || (value === 0 && (column.kind === "date" || column.kind === "day"))) return "";
    if (column.kind === "word") return column.words?.[String(value)] ? t(column.words[String(value)]!) : String(value);
    if (column.kind === "date" || column.kind === "day") return dateOf(Number(value), filed);
    if (column.kind === "places" || Array.isArray(value)) return listed((value as string[]).map((one) => placeNames[one] ?? one));
    if (column.kind === "percent") return filed ? String(value) : `${formatNumber(Number(value))}%`;
    if (column.kind === "change") return filed ? String(value) : `${Number(value) > 0 ? "+" : ""}${formatNumber(Number(value))}%`;
    return typeof value === "number" && !filed ? formatNumber(value) : String(value);
  };
  const filters = spec.filters?.(t, places) ?? [];
  const columns = useMemo(() => [...spec.columns, ...(read ? spec.more?.(t, read.answer) ?? [] : [])], [t, spec, read]);
  const rows = useMemo(() => {
    const wanted = find.trim().toLowerCase();
    const found = (read?.rows ?? []).filter((row) =>
      (String(row.name ?? "").toLowerCase().includes(wanted) || String(row.display_name ?? "").toLowerCase().includes(wanted)) &&
      filters.every((one) => !narrowed[one.id]?.size || one.keeps(row, narrowed[one.id]!)));
    const column = columns.find((one) => one.id === sort.by);
    const value = (row: Row) => (column && (column.kind === "places" || column.kind === "word") ? cell(row, column) : row[sort.by] ?? "");
    return [...found].sort((a, b) => {
      const left = value(a), right = value(b);
      const order = typeof left === "number" && typeof right === "number" ? left - right : String(left).localeCompare(String(right), language);
      return sort.down ? -order : order;
    });
  }, [read, find, sort, language, narrowed]);
  const [drawn, setDrawn] = useState(DRAWN);
  useEffect(() => setDrawn(DRAWN), [read, find, sort, narrowed]);
  const picked = columns.filter((one) => chosen.includes(one.id));
  const save = () => {
    const lines = [[t(spec.nameWord ?? "anColName"), ...picked.map((one) => nameOf(t, one))], ...rows.map((row) => [spec.nameOf(row), ...picked.map((one) => cell(row, one, true))])];
    saveAsCsv(`${spec.kind}-${read?.date ?? ""}.csv`, lines);
  };
  const header = (id: string, label: string, number = false) => (
    <th key={id} className={number ? "m-analytics-number" : undefined} aria-sort={sort.by === id ? (sort.down ? "descending" : "ascending") : undefined}>
      <button type="button" className="m-analytics-sort" onClick={() => setSort((now) => ({ by: id, down: now.by === id ? !now.down : id !== "name" }))}>
        {label} <I.Sort size={12} />
      </button>
    </th>
  );
  return (
    <div className="m-analytics">
      <AdminHead title={t(spec.title)} />
      {read && <DataLine t={t} language={language} date={read.date} updated={read.updated} />}
      {read && spec.note?.(t, read.answer)}
      <div className="m-admin-bar m-analytics-band">
        <span>{t(spec.count, { count: rows.length })}</span>
        <button type="button" className="m-marker-link" disabled={!read} onClick={save}>{t("anCsv")}</button>
        <button type="button" className="m-marker-link" onClick={() => setEditing(true)}>{t("anColumns")}</button>
        <span className="m-analytics-band-right">
          {spec.aside?.(t)}
          <PeriodField t={t} language={language} days={spec.days} month={spec.month} value={period} onChange={setPeriod} />
          {filters.length > 0 && (
            <TableFilter t={t} count={Object.values(narrowed).reduce((sum, one) => sum + one.size, 0)} onReset={() => setNarrowed(starts())}>
              {filters.map((one) => (
                <FilterGroup key={one.id} title={t(one.title)} chosen={narrowed[one.id] ?? new Set()} choices={one.choices} onChange={(next) => setNarrowed((now) => ({ ...now, [one.id]: next }))} />
              ))}
            </TableFilter>
          )}
          <input value={find} placeholder={t(spec.find)} aria-label={t(spec.find)} onChange={(event) => setFind(event.target.value)} />
        </span>
      </div>
      {why && <p className="m-field-error" role="alert">{why}</p>}
      {!read && !why && <div aria-busy="true" />}
      {read && (
        <div className="m-admin-table m-analytics-table">
          <table>
            <thead><tr>{header("name", t(spec.nameWord ?? "anColName"))}{picked.map((one) => header(one.id, nameOf(t, one), RIGHT.has(one.kind)))}</tr></thead>
            <tbody>
              {rows.slice(0, drawn).map((row) => (
                <tr key={String(row[spec.id])}>
                  <td>{spec.nameOf(row)}</td>
                  {picked.map((one) => <td key={one.id} className={RIGHT.has(one.kind) ? "m-analytics-number" : undefined}>{cell(row, one)}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
          <ReadEnd t={t} read={{ reading: false, why: "", left: rows.length > drawn, next: () => setDrawn((now) => now + DRAWN), again: () => {} }} />
          {rows.length === 0 && <p className="m-empty" role="status">{t(read.rows.length || !spec.empty ? "anNoneFound" : spec.empty)}</p>}
        </div>
      )}
      {editing && (
        <ColumnEditor t={t} columns={columns} chosen={chosen} first={spec.first}
          onDone={(next) => (setEditing(false), setChosen(next), localStorage.setItem(keyName, JSON.stringify(next)))} />
      )}
    </div>
  );
}
