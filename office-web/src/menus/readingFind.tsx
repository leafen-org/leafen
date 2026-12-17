// Finding in a workbook only read, as the original's viewer finds: the light
// view draws a sheet only as far as it was scrolled, so what is found is asked
// of the sheet itself (its sheetRead, light-sheet.js), which knows all its
// cells. ⌘F's box paints the cells found where they are drawn and the one shown
// darker, brought into view; closing it leaves that one chosen. Edit › Find and
// replace finds the next cell after the one chosen, in the sheet shown or all
// of them, with nothing to replace.
import { useState } from "react";
import { CaretDownIcon, CloseIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "../i18n";
import type { Found } from "./FindBox";

type Place = { r: number; c: number; text: string };
/** A sheet as the light view gives it to find in: the cells whose words hold some, in all of it; a cell where it is drawn; and one drawn now to be shown. */
type SheetRead = { find: (words: string) => Place[]; cell: (r: number, c: number) => HTMLElement | null; reach: (r: number, c: number) => HTMLElement | null };

const reading = () => document.querySelector<HTMLElement & { sheetRead?: SheetRead }>(".office-stage > main.light:not([hidden])");
const sheetRead = () => reading()?.sheetRead ?? null;
/** The workbook's sheets, as their tabs under the grid, and the one shown. */
const tabs = () => [...document.querySelectorAll<HTMLButtonElement>(".office-stage > nav.sheets button[role=tab]")];
const shownTab = () => tabs().findIndex((tab) => tab.getAttribute("aria-selected") === "true");

/** What the box found in the sheet shown, and which of it is shown; null once the box is closed. */
let marks: { read: SheetRead; cells: Place[]; now: number } | null = null;

/** Paints the cells found that are drawn, the one shown darker, the rest left plain. */
function paint(): void {
  for (const cell of document.querySelectorAll(".office-stage > main.light td.found")) cell.classList.remove("found", "found-now");
  if (!marks) return;
  const { read, cells, now } = marks;
  cells.forEach(({ r, c }, index) => read.cell(r, c)?.classList.add("found", ...(index === now ? ["found-now"] : [])));
}

/** Paints the cells found as the sheet draws more of itself, as it is scrolled. */
const drawn = () => paint();

/** ⌘F's search in the sheet shown: every cell whose words hold `text`, from the first, as the original's viewer counts them. */
export function findInRead(text: string): Promise<Found> {
  const read = sheetRead();
  const cells = read && text ? read.find(text) : [];
  marks = read ? { read, cells, now: -1 } : null;
  reading()?.querySelector(".grid")?.addEventListener("scroll", drawn, { passive: true });
  paint();
  return Promise.resolve({
    count: cells.length,
    first: cells.length ? 0 : -1,
    go: async (at) => {
      if (!marks || !read) return;
      marks.now = at;
      const { r, c } = cells[at];
      const cell = read.reach(r, c);
      paint();
      cell?.scrollIntoView({ block: "nearest", inline: "nearest" });
    },
  });
}

/** The box is closed: the cell shown is the one chosen, as the original's, and nothing stays painted. */
export function stopFinding(): void {
  const shown = marks && marks.now >= 0 ? marks.read.cell(marks.cells[marks.now].r, marks.cells[marks.now].c) : null;
  reading()?.querySelector(".grid")?.removeEventListener("scroll", drawn);
  marks = null;
  paint();
  shown?.click();
}

/** Whether a cell's words are what is sought, as the window's checks say. */
const matches = (text: string, what: string, matchCase: boolean, wholeCell: boolean) => {
  const [words, sought] = matchCase ? [text, what] : [text.toLocaleLowerCase(), what.toLocaleLowerCase()];
  return wholeCell ? words === sought : words.includes(sought);
};

/** The cell after the one chosen that holds what is sought, in the sheet shown or, past its last, the next sheets' — round to the first. */
function next(what: string, all: boolean, matchCase: boolean, wholeCell: boolean): boolean {
  const chosen = reading()?.querySelector<HTMLElement>("td.chosen");
  const from = chosen ? [Number(chosen.dataset.r), Number(chosen.dataset.c)] : [-1, -1];
  const count = all ? Math.max(1, tabs().length) : 1;
  const start = Math.max(0, shownTab());
  for (let step = 0; step <= count; step++) {
    if (step > 0 && all) tabs()[(start + step) % count]?.click();
    const read = sheetRead();
    if (!read) return false;
    const found = read.find(what).filter(({ text }) => matches(text, what, matchCase, wholeCell));
    // In the sheet the search began on, after the cell chosen; coming round to it again, from its first.
    const after = step === 0 ? found.find(({ r, c }) => r > from[0] || (r === from[0] && c > from[1])) : found[0];
    if (after) {
      read.reach(after.r, after.c)?.click();
      return true;
    }
  }
  return false;
}

const scopes: ["workbook" | "sheet", MessageKey][] = [["workbook", "findReplace.allSheets"], ["sheet", "findReplace.thisSheet"]];

/** Edit › Find and replace of a workbook only read, as the original's viewer has it: finding, and what replaces greyed. */
export function ReadingFindReplace({ onClose }: { onClose: () => void }) {
  const [what, setWhat] = useState("");
  const [within, setWithin] = useState<"workbook" | "sheet">("workbook");
  const [matchCase, setMatchCase] = useState(false);
  const [wholeCell, setWholeCell] = useState(false);
  const [said, setSaid] = useState("");
  const find = () => setSaid(next(what, within === "workbook", matchCase, wholeCell) ? "" : t("findReplace.none", { what }));
  return (
    <div className="scrim clear">
      <form className="dialog find-replace sheet" role="dialog" aria-modal="true" aria-labelledby="find-replace-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())} onSubmit={(event) => (event.preventDefault(), onClose())}>
        <div className="notices-head">
          <h2 id="find-replace-title">{t("menu.findReplace")}</h2>
          <button type="button" className="round small" aria-label={t("find.close")} title={t("find.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        <div className="find-rows">
          <span>{t("findReplace.find")}</span>
          <input autoFocus value={what} aria-label={t("findReplace.find")} onChange={(event) => (setWhat(event.target.value), setSaid(""))} />
          <span>{t("findReplace.replace")}</span>
          <input disabled aria-label={t("findReplace.replace")} />
          <span>{t("findReplace.search")}</span>
          <span className="select">
            <select value={within} aria-label={t("findReplace.search")} onChange={(event) => setWithin(event.target.value as typeof within)}>
              {scopes.map(([value, label]) => <option key={value} value={value}>{t(label)}</option>)}
            </select>
            <CaretDownIcon size={16} />
          </span>
        </div>
        <div className="find-checks">
          <label className="check-line"><input type="checkbox" checked={matchCase} onChange={(event) => setMatchCase(event.target.checked)} />{t("findReplace.matchCase")}</label>
          <label className="check-line"><input type="checkbox" checked={wholeCell} onChange={(event) => setWholeCell(event.target.checked)} />{t("findReplace.wholeCell")}</label>
          {/* The light view finds what the cells show; their formulas it can't look in. */}
          <label className="check-line"><input type="checkbox" disabled />{t("findReplace.formulas")}</label>
        </div>
        {said && <p className="field-note" role="status">{said}</p>}
        <div className="dialog-buttons">
          <button type="button" className="pill" disabled={!what} onClick={find}>{t("findReplace.find")}</button>
          <button type="button" className="pill" disabled>{t("findReplace.replace")}</button>
          <button type="button" className="pill" disabled>{t("findReplace.replaceAll")}</button>
          <button type="submit" className="pill primary">{t("fonts.done")}</button>
        </div>
      </form>
    </div>
  );
}
