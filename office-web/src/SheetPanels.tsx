// A spreadsheet's Data › Column stats and Data › Data cleanup › Cleanup
// suggestions, as the original's side sheets: a column's counts, its values
// by how often they come and its sums; and what the sheet's cells may be
// cleaned of — spaces around words, rows written twice —, each done by its
// button. They read the cells' values from the engine and write nothing but
// what is asked.
import { useCallback, useEffect, useMemo, useState } from "react";
import { CaretLeftIcon, CaretRightIcon, CloseIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";
import { letters } from "./menus/smartChips";
import "./sheet-panels.css";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Cell = string | number | boolean | null;

/** The sheet's cells from its first to the last used, row by row; none of a sheet with none used, whose range is null. */
async function used(engine: Engine): Promise<Cell[][]> {
  const { range } = ((await engine("sheet.read", {}).catch(() => null)) ?? {}) as { range?: string | null };
  const end = range?.split(":").pop();
  if (!end) return [];
  return (((await engine("sheet.read", { range: `A1:${end}`, formulas: true }).catch(() => null)) ?? {}) as { values?: Cell[][] }).values ?? [];
}
const blank = (value: Cell | undefined) => value === null || value === undefined || value === "";
const shown = (value: Cell) => (typeof value === "number" ? value.toLocaleString(undefined, { maximumFractionDigits: 8 }) : String(value));

export function ColumnStats({ engine, column: first, onClose }: { engine: Engine; column: number; onClose: () => void }) {
  const [rows, setRows] = useState<Cell[][]>([]);
  const [column, setColumn] = useState(first);
  const [skip, setSkip] = useState(0);
  const [chart, setChart] = useState<"count" | "spread">("count");
  const [often, setOften] = useState(true);
  useEffect(() => void used(engine).then(setRows), [engine]);
  const width = Math.max(1, ...rows.map((row) => row.length));
  const values = useMemo(() => rows.slice(skip).map((row) => row[column - 1] ?? null), [rows, skip, column]);
  const filled = values.filter((value) => !blank(value));
  const numbers = filled.filter((value): value is number => typeof value === "number").sort((one, other) => one - other);
  const counts = useMemo(() => {
    const kept = new Map<string, number>();
    for (const value of filled) kept.set(shown(value), (kept.get(shown(value)) ?? 0) + 1);
    return [...kept.entries()];
  }, [filled]);
  const ranked = [...counts].sort((one, other) => (often ? other[1] - one[1] : one[1] - other[1]) || one[0].localeCompare(other[0], undefined, { numeric: true })).slice(0, 10);
  const sum = numbers.reduce((total, value) => total + value, 0);
  const middle = numbers.length ? (numbers.length % 2 ? numbers[(numbers.length - 1) / 2] : (numbers[numbers.length / 2 - 1] + numbers[numbers.length / 2]) / 2) : null;
  // The spread: the numbers in up to eight equal steps from the least to the most.
  const spread = useMemo(() => {
    if (!numbers.length) return [];
    const [least, most] = [numbers[0], numbers[numbers.length - 1]];
    const steps = Math.min(8, new Set(numbers).size);
    const size = (most - least) / steps || 1;
    const bins = Array.from({ length: steps }, (_, at) => ({ label: shown(least + at * size), n: 0 }));
    for (const value of numbers) bins[Math.min(steps - 1, Math.floor((value - least) / size))].n += 1;
    return bins.map(({ label, n }): [string, number] => [label, n]);
  }, [numbers]);
  const bars = chart === "count" ? [...counts].sort((one, other) => one[0].localeCompare(other[0], undefined, { numeric: true })).slice(0, 12) : spread;
  const tallest = Math.max(1, ...bars.map(([, n]) => n));
  // The column's first cell names it; empty, its letter does.
  const head = rows[0]?.[column - 1];
  const name = blank(head) ? letters(column) : shown(head ?? null);
  const facts: [string, string][] = [
    [t("stats.rows"), values.length.toLocaleString()], [t("stats.empty"), (values.length - filled.length).toLocaleString()], [t("stats.unique"), counts.length.toLocaleString()],
    ...(numbers.length ? ([[t("stats.sum"), shown(sum)], [t("stats.average"), shown(sum / numbers.length)], [t("stats.median"), shown(middle)],
      [t("stats.min"), shown(numbers[0])], [t("stats.max"), shown(numbers[numbers.length - 1])]] as [string, string][]) : []),
  ];
  return (
    <aside className="comments sheet-panel" aria-label={t("data.columnStats")}>
      <div className="comments-head">
        <h2>{t("data.columnStats")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      <div className="stats-column">
        <strong>{name}</strong>
        <button className="round small" aria-label={t("stats.previous")} title={t("stats.previous")} disabled={column <= 1} onClick={() => setColumn(column - 1)}><CaretLeftIcon size={18} /></button>
        <button className="round small" aria-label={t("stats.next")} title={t("stats.next")} disabled={column >= width} onClick={() => setColumn(column + 1)}><CaretRightIcon size={18} /></button>
      </div>
      <div className="stats-skip">
        <span>{t("stats.skip")}</span>
        <button type="button" aria-label={t("stats.fewer")} disabled={!skip} onClick={() => setSkip(skip - 1)}>−</button>
        <output>{skip}</output>
        <button type="button" aria-label={t("stats.more")} disabled={skip >= rows.length} onClick={() => setSkip(skip + 1)}>+</button>
      </div>
      <section className="stats-card">
        <div className="stats-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={chart === "count"} onClick={() => setChart("count")}>{t("stats.count")}</button>
          <button type="button" role="tab" aria-selected={chart === "spread"} disabled={!numbers.length} onClick={() => setChart("spread")}>{t("stats.spread")}</button>
        </div>
        <div className="stats-bars">
          {bars.map(([label, n]) => (
            <div key={label} className="stats-bar" title={`${label}: ${n}`}><span style={{ blockSize: `${(n / tallest) * 100}%` }} /><small>{label}</small></div>
          ))}
        </div>
      </section>
      <section className="stats-card">
        <div className="stats-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={often} onClick={() => setOften(true)}>{t("stats.often")}</button>
          <button type="button" role="tab" aria-selected={!often} onClick={() => setOften(false)}>{t("stats.rarely")}</button>
        </div>
        <div className="stats-table"><span>{t("stats.value")}</span><span>{t("stats.frequency")}</span>
          {ranked.map(([value, n]) => [<strong key={`v${value}`}>{value}</strong>, <span key={`n${value}`}>{n}</span>])}</div>
      </section>
      <dl className="stats-facts">{facts.map(([what, value]) => [<dt key={`t${what}`}>{what}</dt>, <dd key={`d${what}`}>{value}</dd>])}</dl>
      <p className="stats-note">{t("stats.note")}</p>
    </aside>
  );
}

/** The cells whose words have spaces around them or runs of them, and the rows written again below, as the sheet's used cells have them. */
function suggestionsOf(rows: Cell[][]) {
  const spaced = rows.flat().filter((value) => typeof value === "string" && !value.startsWith("=") && value.replace(/\s+/gu, " ").trim() !== value).length;
  const seen = new Set<string>();
  let twice = 0;
  for (const row of rows.slice(1)) {
    if (row.every(blank)) continue;
    const key = JSON.stringify(row);
    if (seen.has(key)) twice += 1;
    seen.add(key);
  }
  return { spaced, twice };
}

export function CleanupPanel({ engine, ran, onStats, onClose }: { engine: Engine; ran: () => void; onStats: () => void; onClose: () => void }) {
  const [rows, setRows] = useState<Cell[][] | null>(null);
  const read = useCallback(() => void used(engine).then(setRows), [engine]);
  useEffect(read, [read]);
  const { spaced, twice } = suggestionsOf(rows ?? []);
  const apply = async (what: "spaces" | "twice") => {
    if (what === "twice") await engine("data.removeDuplicates", { header: true }).catch(() => undefined);
    else {
      const values = (rows ?? []).map((row) => row.map((value) => (typeof value === "string" && !value.startsWith("=") ? value.replace(/\s+/gu, " ").trim() : value)));
      const width = Math.max(1, ...values.map((row) => row.length));
      await engine("range.setValues", { range: `A1:${letters(width)}${values.length}`, values, parse: false }).catch(() => undefined);
    }
    ran();
    read();
  };
  return (
    <aside className="comments sheet-panel" aria-label={t("data.cleanupSuggestions")}>
      <div className="comments-head">
        <h2>{t("data.cleanupSuggestions")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      {rows && !spaced && !twice && <p className="cleanup-none">{t("cleanup.none")}</p>}
      {spaced > 0 && (
        <section className="stats-card cleanup-card"><strong>{t("cleanup.spaces", { n: spaced })}</strong>
          <button type="button" className="pill" onClick={() => void apply("spaces")}>{t("data.trim")}</button></section>
      )}
      {twice > 0 && (
        <section className="stats-card cleanup-card"><strong>{t("cleanup.twice", { n: twice })}</strong>
          <button type="button" className="pill" onClick={() => void apply("twice")}>{t("data.duplicates")}</button></section>
      )}
      <section className="stats-card cleanup-done">
        <strong>{t("cleanup.done")}</strong>
        <p>{t("cleanup.doneMore")}</p>
        <button type="button" className="cleanup-stats" onClick={onStats}>{t("cleanup.stats")}</button>
      </section>
    </aside>
  );
}
