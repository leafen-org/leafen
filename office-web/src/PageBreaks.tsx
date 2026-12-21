// Set custom page breaks, over a sheet's Print settings (PrintSettings.tsx), as the original's: the sheet as it
// stands, under its columns' letters and beside its rows' numbers, with a line where each page ends — dashed where
// the paper ends it, solid where the person does. A line is dragged to another edge between two rows or columns;
// dragged further than the paper reaches, the pages are printed smaller, so that all up to it fits. One of the
// person's own is taken away by its ×, Reset takes them all, and Confirm breaks puts them in the sheet's settings,
// where Excel keeps its own. The sheet is drawn as its file is written (sheetPicture.ts), what shows of it alone.
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ArrowLeftIcon, CloseIcon, PlusIcon } from "@leafen/shared-web/icons";
import type { Control } from "./engineCalls";
import { t } from "./i18n";
import { afterDrag, edgesOf, nearest, type Axis, type Breaks, type Edges, type PageList } from "./pageBreakLines";
import { drawHeads, lettersOf } from "./sheetPages";
import { drawCells, sizesOf, type Words } from "./sheetPicture";
import { Book, type Sheet } from "./workbook";

type Drawn = { book: Book; sheet: Sheet; words: Words; lefts: number[]; tops: number[] };
const zooms = [0.5, 0.75, 1, 1.25, 1.5, 2];
/** The band of the columns' letters, and the column of the rows' numbers. */
const head = { tall: 23, wide: 46 };
/** How many rows' words are read at once, and the most columns. */
const rowsAtOnce = 200;
const columnsMost = 256;

export function PageBreaks({ control, name, active, start, pagesWith, onCancel, onDone }: {
  control: Control;
  /** The sheet's name, and its place among all. */
  name: string;
  active: number;
  /** The breaks and the scale it opens with. */
  start: Breaks;
  /** The pages the sheet is printed on with these breaks, tried in the workbook. */
  pagesWith: (breaks: Breaks) => Promise<PageList>;
  onCancel: () => void;
  onDone: (breaks: Breaks) => void;
}) {
  const [breaks, setBreaks] = useState(start);
  const [edges, setEdges] = useState<Edges | null>(null);
  const [drawn, setDrawn] = useState<Drawn | null>(null);
  const [zoom, setZoom] = useState(1);
  const [dragged, setDragged] = useState<{ axis: Axis; from: number; to: number } | null>(null);
  const [failed, setFailed] = useState(false);
  const scroller = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const changed = breaks.rows.length > 0 || breaks.columns.length > 0 || breaks.scale !== 100;
  const turn = useRef(0);
  /** The line that has the keys once the pages are laid out anew: the one moved, where it went; the sheet, for one taken away. */
  const keysTo = useRef<string | null>(null);

  /** Has the breaks tried, and shows where the pages end with them; of several asked for at once the last. */
  const lay = useCallback(async (next: Breaks) => {
    const mine = (turn.current += 1);
    const pages = await pagesWith(next).catch(() => null);
    if (mine !== turn.current) return null;
    if (!pages?.length) return setFailed(true), null;
    const found = edgesOf(pages);
    setEdges(found);
    return found;
  }, [pagesWith]);

  // The sheet as the workbook holds it now, its sizes and looks, and the words of its first rows.
  useEffect(() => {
    let live = true;
    void (async () => {
      const [{ base64 }, found] = await Promise.all([control.execute("file.saveBytes", { format: "xlsx" }) as Promise<{ base64: string }>, lay(start)]);
      const book = await Book.of(Uint8Array.from(atob(base64), (letter) => letter.charCodeAt(0)));
      const sheet = await book?.sheet(name);
      if (!book || !sheet || !found) throw new Error("the sheet can't be read");
      const [rows, columns] = [found.row.end, Math.min(columnsMost, found.column.end)];
      const words = await wordsOf(control, active, 0, Math.min(rows, rowsAtOnce), columns);
      const { widthOf, heightOf } = sizesOf(book, sheet, words);
      const along = (from: number, count: number, size: (at: number) => number) => {
        const at = [from];
        for (let n = 0; n < count; n += 1) at.push(at[n] + size(n));
        return at;
      };
      if (live) setDrawn({ book, sheet, words, lefts: along(head.wide, columns, widthOf), tops: along(head.tall, rows, heightOf) });
    })().catch(() => live && setFailed(true));
    return () => {
      live = false;
    };
  }, [control, name, active, start, lay]);

  const width = drawn?.lefts.at(-1) ?? 0;
  const height = drawn?.tops.at(-1) ?? 0;
  /** Draws what shows: the canvas stands still over the sheet as it scrolls. */
  const draw = useCallback(() => {
    const [box, on] = [scroller.current, canvas.current];
    if (!box || !on || !drawn) return;
    const [wide, tall] = [Math.min(box.clientWidth, width * zoom), Math.min(box.clientHeight, height * zoom)];
    const ratio = window.devicePixelRatio;
    on.width = Math.round(wide * ratio);
    on.height = Math.round(tall * ratio);
    Object.assign(on.style, { width: `${wide}px`, height: `${tall}px` });
    const sheetAt = on.parentElement!.getBoundingClientRect(), boxAt = box.getBoundingClientRect();
    const [x, y] = [Math.max(0, boxAt.left - sheetAt.left) / zoom, Math.max(0, boxAt.top - sheetAt.top) / zoom];
    on.style.translate = `${x * zoom}px ${y * zoom}px`;
    const { tops, words } = drawn;
    const from = Math.max(0, tops.findIndex((top) => top > y) - 1);
    const last = tops.findIndex((top) => top >= y + tall / zoom);
    const to = last < 0 ? tops.length - 1 : last;
    const context = on.getContext("2d")!;
    context.fillStyle = "white"; // check-colors: data — the file's own sheet
    context.fillRect(0, 0, on.width, on.height);
    context.scale(ratio * zoom, ratio * zoom);
    context.translate(-x, -y);
    drawCells(context, drawn, from, to);
    drawHeads(context, drawn.lefts, tops, from, to, true);
    // Words not read yet, of rows further down, are, and then drawn.
    const missing = Math.floor(Array.from({ length: to - from }, (_, n) => from + n).find((row) => !words[row]) ?? -1);
    if (missing < 0) return;
    const block = Math.floor(missing / rowsAtOnce) * rowsAtOnce;
    for (let row = block; row < Math.min(tops.length - 1, block + rowsAtOnce); row += 1) words[row] ??= [];
    void wordsOf(control, active, block, Math.min(tops.length - 1, block + rowsAtOnce), drawn.lefts.length - 1).then((read) => {
      read.forEach((row, at) => (words[block + at] = row));
      draw();
    }, () => undefined);
  }, [drawn, width, height, zoom, control, active]);
  useLayoutEffect(() => {
    draw();
    const box = scroller.current;
    if (!box) return;
    const sized = new ResizeObserver(draw);
    sized.observe(box);
    box.addEventListener("scroll", draw, { passive: true });
    return () => {
      sized.disconnect();
      box.removeEventListener("scroll", draw);
    };
  }, [draw]);
  useEffect(() => void scroller.current?.focus({ preventScroll: true }), []);
  useEffect(() => {
    if (keysTo.current === null) return;
    const line = keysTo.current && scroller.current?.querySelector<HTMLElement>(`[data-line="${keysTo.current}"]`);
    (line || scroller.current)?.focus({ preventScroll: true });
  }, [edges]);

  const sizes = useMemo(() => ({ row: drawn?.tops ?? [], column: drawn?.lefts ?? [] }), [drawn]);
  const put = (next: Breaks) => {
    keysTo.current = "";
    setBreaks(next);
    void lay(next);
  };
  /** Puts a line dragged where it was let go, the pages made smaller where it is further than the paper reaches. */
  const move = async (axis: Axis, from: number, to: number) => {
    if (!edges || from === to) return;
    keysTo.current = `${axis}${to}`;
    const next = afterDrag(breaks, edges, sizes[axis], axis, from, to);
    setBreaks(next.breaks);
    // The line stands where it was let go at once; where the pages after it end, the engine says then.
    setEdges({ ...edges, [axis]: { ...edges[axis], starts: next.starts } });
    let found = await lay(next.breaks);
    // Counted by the sizes drawn here: the engine's own pages say whether it is small enough.
    for (let { breaks: tried } = next; found && tried.scale > 10 && next.within && found[axis].starts.some((at) => at > next.within![0] && at < next.within![1]);) {
      tried = { ...tried, scale: tried.scale - 1 };
      setBreaks(tried);
      found = await lay(tried);
    }
  };
  const line = (axis: Axis, at: number) => {
    const own = breaks[axis === "row" ? "rows" : "columns"].includes(at);
    const shown = dragged?.axis === axis && dragged.from === at ? dragged.to : at;
    const across = axis === "column";
    const place = (event: { clientX: number; clientY: number; currentTarget: Element }) => {
      const sheetAt = event.currentTarget.parentElement!.getBoundingClientRect();
      return nearest(sizes[axis], (across ? event.clientX - sheetAt.left : event.clientY - sheetAt.top) / zoom);
    };
    const named = t(across ? "print.breakBeforeColumn" : "print.breakBeforeRow", { name: across ? lettersOf(shown) : String(shown + 1) });
    const remove = () => put({ ...breaks, [across ? "columns" : "rows"]: breaks[across ? "columns" : "rows"].filter((one) => one !== at) });
    return (
      <div key={`${axis}${at}`} data-line={`${axis}${at}`} role="separator" tabIndex={0} aria-orientation={across ? "vertical" : "horizontal"} aria-label={named} aria-valuenow={shown}
        className={`break-line ${axis}${own ? " own" : ""}${shown !== at ? " moving" : ""}`} style={across ? { left: sizes.column[shown] * zoom } : { top: sizes.row[shown] * zoom }}
        onPointerDown={(event) => {
          if (event.button !== 0 || (event.target as Element).closest("button")) return;
          event.currentTarget.setPointerCapture(event.pointerId);
          setDragged({ axis, from: at, to: at });
        }}
        onPointerMove={(event) => dragged?.axis === axis && dragged.from === at && setDragged({ axis, from: at, to: place(event) })}
        onPointerUp={() => {
          if (dragged?.axis !== axis || dragged.from !== at) return;
          setDragged(null);
          void move(axis, at, dragged.to);
        }}
        onPointerCancel={() => setDragged(null)}
        onKeyDown={(event) => {
          const by = event.key === (across ? "ArrowLeft" : "ArrowUp") ? -1 : event.key === (across ? "ArrowRight" : "ArrowDown") ? 1 : 0;
          if (by) (event.preventDefault(), void move(axis, at, Math.max(1, at + by)));
          else if (own && (event.key === "Delete" || event.key === "Backspace")) (event.preventDefault(), remove());
        }}>
        {own && <button type="button" aria-label={t("print.breakRemove", { name: named })} title={t("print.breakRemove", { name: named })} onClick={remove}><CloseIcon size={14} /></button>}
      </div>
    );
  };
  const shownLines = edges && drawn ? (["row", "column"] as const).flatMap((axis) => edges[axis].starts.filter((at) => sizes[axis][at] !== undefined).map((at) => line(axis, at))) : [];
  return (
    <div className="print-settings breaking" role="dialog" aria-modal="true" aria-label={t("print.breaks")} onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), dragged ? setDragged(null) : onCancel())}>
      <header>
        <button type="button" className="back" onClick={onCancel}><ArrowLeftIcon size={18} />{t("home.cancel")}</button>
        <span role="status">{t("print.breaksScale", { percent: breaks.scale })}</span>
        <button type="button" disabled={!changed} onClick={() => put({ rows: [], columns: [], scale: 100 })}>{t("print.breaksReset")}</button>
        <button type="button" className="go" disabled={!edges || failed} onClick={() => onDone(breaks)}>{t("print.breaksDone")}</button>
      </header>
      <div className="print-pages">
        <div className="print-scroll" ref={scroller} tabIndex={-1} aria-label={t("print.breaks")}>
          {failed ? <p className="print-failed" role="alert">{t("print.failed")}</p> : !drawn ? <p className="print-failed" role="status">{t("app.loading")}</p> : (
            <div className="break-sheet" style={{ width: width * zoom, height: height * zoom }}>
              <canvas ref={canvas} role="img" aria-label={name} />
              {(["column", "row"] as const).flatMap((axis) => [edges?.[axis].start ?? 0, sizes[axis].length - 1].map((at, end) => (
                <i key={`${axis}${end}`} className={`break-edge ${axis}`} style={axis === "column" ? { left: sizes.column[at] * zoom } : { top: sizes.row[at] * zoom }} />
              )))}
              {shownLines}
            </div>
          )}
        </div>
        <div className="print-zoom">
          <button type="button" aria-label={t("print.zoomIn")} title={t("print.zoomIn")} disabled={zoom === zooms.at(-1)} onClick={() => setZoom(zooms[zooms.indexOf(zoom) + 1])}><PlusIcon /></button>
          <button type="button" aria-label={t("print.zoomOut")} title={t("print.zoomOut")} disabled={zoom === zooms[0]} onClick={() => setZoom(zooms[zooms.indexOf(zoom) - 1])}><span aria-hidden="true">−</span></button>
        </div>
      </div>
    </div>
  );
}

/** The words a sheet shows in rows `from` up to `to`, and whether each is a number's. */
async function wordsOf(control: Control, sheet: number, from: number, to: number, columns: number): Promise<Words> {
  if (to <= from || !columns) return [];
  const range = `A${from + 1}:${lettersOf(columns - 1)}${to}`;
  const [shown, values] = (await Promise.all([control.execute("sheet.read", { sheet, range, formatted: true }), control.execute("sheet.read", { sheet, range, formatted: false })])) as { values: unknown[][] }[];
  return shown.values.map((row, at) => row.map((word, column) => ({ words: word === null || word === undefined ? "" : String(word), number: typeof values.values[at]?.[column] === "number" })));
}
