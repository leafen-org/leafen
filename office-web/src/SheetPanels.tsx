// A spreadsheet's Data › Column stats and Data › Data cleanup › Cleanup
// suggestions, as the original's side sheets: a column's counts, its values
// by how often they come and its sums; and what the sheet's cells may be
// cleaned of — spaces around words, rows written twice —, each done by its
// button. They read the cells from the engine (menus/sheetCells.ts) and write
// nothing but what is asked: a button looks the sheet over again as it is
// pressed, and does what it finds then, in the sheet it found it in.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { CaretLeftIcon, CaretRightIcon, CloseIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";
import { cellsOf, columnOf, putTrimmed, spaced, TooLarge, type Cell, type Engine } from "./menus/sheetCells";
import { saidOf } from "./refusals";
import { letters } from "./menus/smartChips";
import "./sheet-panels.css";

const blank = (value: Cell | undefined) => value === null || value === undefined || value === "";
const shown = (value: Cell) => (typeof value === "number" ? value.toLocaleString(undefined, { maximumFractionDigits: 8 }) : typeof value === "object" && value ? value.error : String(value));
/** Values by what they show, numbers in them as numbers: "2" before "10". */
const byName = new Intl.Collator(undefined, { numeric: true }).compare;
/** What a panel says where the sheet couldn't be read: none of it is shown as if it held nothing. */
const unread = (error: unknown) => (error instanceof TooLarge ? t("data.tooLarge") : saidOf(error));

/** Tells `changed` as the workbook isn't what it was when last looked at, asked again each time the person has pressed or typed (`seen`); answers what to call once it is looked at. */
function useChanges(engine: Engine, seen: unknown, changed: () => void): () => Promise<void> {
  const last = useRef<string | null>(null);
  const tell = useRef(changed);
  tell.current = changed;
  const history = useCallback(async () => JSON.stringify(await engine("history.list", {}).catch(() => null)), [engine]);
  useEffect(() => {
    void history().then((now) => {
      if (last.current !== null && last.current !== now) tell.current();
      last.current = now;
    });
  }, [history, seen]);
  return useCallback(async () => void (last.current = await history()), [history]);
}

export function ColumnStats({ engine, column: first, seen, onClose }: { engine: Engine; column: number; seen?: unknown; onClose: () => void }) {
  const [{ values: rows, columns: width }, setRead] = useState<{ values: Cell[]; columns: number }>({ values: [], columns: 1 });
  const [failed, setFailed] = useState("");
  const [column, setColumn] = useState(first);
  const [skip, setSkip] = useState(0);
  const [chart, setChart] = useState<"count" | "spread">("count");
  const [often, setOften] = useState(true);
  const [changes, setChanges] = useState(0);
  useChanges(engine, seen, () => setChanges(changes + 1));
  useEffect(() => {
    let gone = false;
    void columnOf(engine, column).then((read) => !gone && (setRead(read), setFailed("")), (error: unknown) => !gone && setFailed(unread(error)));
    return () => {
      gone = true;
    };
  }, [engine, column, changes]);
  // A column's values are worked out as they are read, not each time the panel is drawn: a long one's take a moment.
  const { values, filled, numbers, counts } = useMemo(() => {
    const after = rows.slice(skip);
    const full = after.filter((value) => !blank(value));
    const kept = new Map<string, number>();
    for (const value of full) kept.set(shown(value), (kept.get(shown(value)) ?? 0) + 1);
    return {
      values: after,
      filled: full,
      numbers: full.filter((value): value is number => typeof value === "number").sort((one, other) => one - other),
      // By name, as the counts' chart shows them; a tie in how often they come keeps this order.
      counts: [...kept.entries()].sort((one, other) => byName(one[0], other[0])),
    };
  }, [rows, skip]);
  const ranked = useMemo(() => [...counts].sort((one, other) => (often ? other[1] - one[1] : one[1] - other[1])).slice(0, 10), [counts, often]);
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
  const bars = chart === "count" ? counts.slice(0, 12) : spread;
  const tallest = Math.max(1, ...bars.map(([, n]) => n));
  // The column's first cell names it; empty, its letter does.
  const head = rows[0];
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
      {failed ? <p className="cleanup-none" role="alert">{failed}</p> : (
        <>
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
        </>
      )}
    </aside>
  );
}

type Found = { sheet: string; spaces: { column: number; row: number; text: string }[]; twice: number[] };
/**
 * What the sheet shown may be cleaned of: the cells whose words have spaces around them or runs of them, and the rows
 * that say what one above them says, by what they show and whatever its capitals, as the original's.
 */
async function lookOver(engine: Engine): Promise<Found | null> {
  const cells = await cellsOf(engine, "all");
  if (!cells) return null;
  const said = new Set<string>();
  const twice = cells.shown.flatMap((row, at) => {
    if (!at || row.every(blank)) return [];
    const key = JSON.stringify(row).toLowerCase();
    return said.has(key) ? [cells.range.from[1] + at] : (said.add(key), []);
  });
  return { sheet: cells.sheet, spaces: await spaced(engine, cells), twice };
}
/** Rows as the engine names several, those one after another together: "5:5,8:9". */
function rowsNamed(rows: number[]): string {
  const runs: [number, number][] = [];
  for (const row of rows) {
    const last = runs[runs.length - 1];
    if (last?.[1] === row - 1) last[1] = row;
    else runs.push([row, row]);
  }
  return runs.map(([first, last]) => `${first}:${last}`).join(",");
}

export function CleanupPanel({ engine, seen, ran, onRefused, onStats, onClose }: {
  engine: Engine;
  seen: unknown;
  ran: () => void;
  /** Says why the engine wouldn't do what was pressed for. */
  onRefused: (error: unknown) => void;
  onStats: () => void;
  onClose: () => void;
}) {
  // Null where the sheet holds nothing; words where it couldn't be read.
  const [found, setFound] = useState<Found | string | null>(null);
  const [read, setRead] = useState(false);
  const [old, setOld] = useState(false);
  const [busy, setBusy] = useState(false);
  const looked = useChanges(engine, seen, () => setOld(true));
  const look = useCallback(async () => {
    const now = await lookOver(engine).catch(unread);
    await looked();
    setFound(now);
    setRead(true);
    setOld(false);
    return now;
  }, [engine, looked]);
  useEffect(() => void look(), [look]);
  const { spaces, twice } = found && typeof found !== "string" ? found : { spaces: [], twice: [] };
  const apply = async (what: "spaces" | "twice") => {
    setBusy(true);
    const now = await look();
    // Another sheet shown by now is looked over, and cleaned of nothing till its own button is pressed.
    if (now && typeof now !== "string" && typeof found !== "string" && now.sheet === found?.sheet) {
      if (what === "spaces" && now.spaces.length) await putTrimmed(engine, now.sheet, now.spaces).catch(onRefused);
      if (what === "twice" && now.twice.length) await engine("home.deleteRows", { rows: rowsNamed(now.twice) }).catch(onRefused);
      ran();
      await look();
    }
    setBusy(false);
  };
  return (
    <aside className="comments sheet-panel" aria-label={t("data.cleanupSuggestions")}>
      <div className="comments-head">
        <h2>{t("data.cleanupSuggestions")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      {old && (
        <div className="cleanup-old" role="status"><span>{t("cleanup.old")}</span>
          <button type="button" onClick={() => void look()}>{t("fate.reload")}</button></div>
      )}
      {typeof found === "string" ? <p className="cleanup-none" role="alert">{found}</p>
        : read && !spaces.length && !twice.length && <p className="cleanup-none">{t("cleanup.none")}</p>}
      {spaces.length > 0 && (
        <section className="stats-card cleanup-card"><strong>{t("cleanup.spaces", { n: spaces.length })}</strong>
          <button type="button" className="pill" disabled={busy} onClick={() => void apply("spaces")}>{t("data.trim")}</button></section>
      )}
      {twice.length > 0 && (
        <section className="stats-card cleanup-card"><strong>{t("cleanup.twice", { n: twice.length })}</strong>
          <button type="button" className="pill" disabled={busy} onClick={() => void apply("twice")}>{t("data.duplicates")}</button></section>
      )}
      <section className="stats-card cleanup-done">
        <strong>{t("cleanup.done")}</strong>
        <p>{t("cleanup.doneMore")}</p>
        <button type="button" className="cleanup-stats" onClick={onStats}>{t("cleanup.stats")}</button>
      </section>
    </aside>
  );
}
