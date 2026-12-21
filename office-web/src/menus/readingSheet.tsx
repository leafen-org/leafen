// What one who only reads a workbook does with its Data menu, as the original's viewer lets them, the file
// left as it is (the light view's bookRead, light-sheet-tools.js): Sort sheet by the chosen cell's column, on
// their screen alone; Named ranges, a side panel listing the workbook's names, each going to and choosing its
// range; Column stats, the editors' side panel (SheetPanels.tsx), its cells read from the sheet as it is drawn.
import { CloseIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "../i18n";
import { ColumnStats } from "../SheetPanels";
import { rangeOf } from "./sheetCells";
import type { Ask, Line } from "./types";
import "./reading-sheet.css";

type Cell = string | number | boolean | null;
type BookRead = {
  names: () => { name: string; ref: string; sheet: string | null }[];
  rows: () => Cell[][];
  sort: (c: number, descending: boolean) => boolean;
  go: (ref: string) => boolean;
};
type SheetRead = { chosen?: () => { r: number; c: number } | null };

const read = () => document.querySelector<HTMLElement & { bookRead?: BookRead; sheetRead?: SheetRead }>(".office-stage > main.light:not([hidden])");
/** A column's letters, from 0: A, …, Z, AA. */
export const letters = (c: number): string => (c < 26 ? "" : letters(Math.floor(c / 26) - 1)) + String.fromCharCode(65 + (c % 26));
/** The column of the cell chosen, or the first. */
const chosenColumn = () => read()?.sheetRead?.chosen?.()?.c ?? 0;

export type SheetPanel = "names" | "stats";

/** Data's lines of a workbook read that it does; the rest of the menu is the caller's. */
export function readingSheetLines(open: (panel: SheetPanel) => void, ask: () => (asked: Ask) => void): { sort: Line; names: Line; stats: Line } {
  const sort = (descending: boolean): Line => ({
    label: descending ? "reading.sortDown" : "reading.sortUp", textAt: () => t(descending ? "reading.sortDown" : "reading.sortUp", { column: letters(chosenColumn()) }),
    // The column's name in bold, as the original's.
    strong: () => t("menu.columnNamed", { column: letters(chosenColumn()) }),
    // The menu goes at the press; the rows are put in order after the next frame.
    do: () => void window.requestAnimationFrame(() => window.setTimeout(() => {
      if (read()?.bookRead?.sort(chosenColumn(), descending) === false) ask()({ title: "data.sort", fields: [], press: "ask.done", then: () => undefined, told: [["reading.sortMerged", ""]] });
    })),
  });
  return {
    sort: { label: "data.sort", sub: [sort(false), sort(true)] },
    names: { label: "data.names", do: () => open("names") },
    stats: { label: "data.columnStats", do: () => open("stats") },
  };
}

/** The side panel a workbook read shows: its named ranges, or a column's stats. */
export function ReadingSheetPanel({ panel, onClose }: { panel: SheetPanel; onClose: () => void }) {
  if (panel === "stats") return <ColumnStats engine={readEngine} column={chosenColumn() + 1} onClose={onClose} />;
  const title: MessageKey = "data.names";
  return (
    <aside className={`comments reading-sheet ${panel}`} aria-label={t(title)}>
      <div className="comments-head">
        <h2>{t(title)}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      <NamedRanges />
    </aside>
  );
}

function NamedRanges() {
  const names = read()?.bookRead?.names() ?? [];
  if (!names.length) return <p className="reading-sheet-none">{t("reading.noNames")}</p>;
  return (
    <ul className="reading-sheet-names">
      {names.map(({ name, ref }) => (
        <li key={name}>
          <button type="button" onClick={() => read()?.bookRead?.go(ref)}>
            <span className="reading-sheet-name">{name}</span>
            <span className="reading-sheet-ref">{ref.replace(/\$/gu, "").replace(/^'((?:[^']|'')+)'!/u, (_, sheet: string) => `${sheet.replace(/''/gu, "'")}!`)}</span>
          </button>
        </li>
      ))}
    </ul>
  );
}

/** The sheet read as the editors' panels read a sheet from their engine (menus/sheetCells.ts): how far it goes from A1, then a range's values. */
async function readEngine(command: string, params?: object): Promise<unknown> {
  const rows = read()?.bookRead?.rows() ?? [];
  if (command === "document.inspect") {
    // Counted a row at a time: a sheet has more rows than a call takes arguments.
    const widest = rows.reduce((most, row) => Math.max(most, row.length), 1);
    return { sheets: [{ name: "", usedRange: rows.length ? `A1:${letters(widest - 1)}${rows.length}` : null }], activeSheet: 0 };
  }
  if (command !== "sheet.read") return null;
  const { from, to } = rangeOf((params as { range?: string } | undefined)?.range);
  return { values: rows.slice(from[1] - 1, to[1]).map((row) => row.slice(from[0] - 1, to[0])) };
}
