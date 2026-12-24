// A sheet's printing (⌘P, File › Print, the toolbar's), the Print settings over
// the whole page: its pages as they will be printed, and beside them what is
// printed, the paper, how it is scaled, the margins, the grid and the order of
// the pages, and what the header and the footer say. The settings are the
// workbook's own, as Excel keeps them with each sheet: they are put there as
// they are chosen, so that the pages drawn are the ones printed, taken back by
// Cancel, and one step to undo where Next keeps them. File › Download › PDF
// opens the same to export: what is chosen is kept as a PDF instead of printed
// (`keeping`).
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { ArrowLeftIcon, CaretDownIcon, CaretUpIcon, PlusIcon } from "@leafen/shared-web/icons";
import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { together, type Call, type Control } from "./engineCalls";
import { entered } from "./entered";
import { formatNumber, t, type MessageKey } from "./i18n";
import { PageBreaks } from "./PageBreaks";
import type { Breaks, PageList } from "./pageBreakLines";
import { drawAside, drawPage, putDrawn, readPdf, type Drawable } from "./printPages";
import type { PrintedPart } from "./printing";
import {
  asFields, breaking, broken, centimetres, dated, frozenOf, hasField, inchesOf, joined, marginSet, marginsOf, papers, partsOf, scaled, scalingOf, sideNames, unbroken, withField, written,
  type Field, type Margins, type Printed, type Scaling, type Setup, type Side,
} from "./printSetup";
import "./print-settings.css";

type Sheet = { name: string; visibility?: string; freeze?: unknown };
type Size = { width: number; height: number };
/** The pages printed, and those in view drawn before they show, by their places, so that none shows blank. */
type Pages = { pdf: Drawable; bytes: Uint8Array; sizes: Size[]; drawn: Map<number, HTMLCanvasElement> };
type Room = { wide: number; tall: number };

const inTenths = (value: number) => formatNumber(value, { minimumFractionDigits: 1, maximumFractionDigits: 1 });
const scalings: [Scaling, MessageKey][] = [["normal", "print.scaleNormal"], ["width", "print.fitWidth"], ["height", "print.fitHeight"], ["page", "print.fitPage"], ["custom", "print.custom"]];
const marginNames: [Margins, MessageKey][] = [["normal", "print.marginsNormal"], ["narrow", "print.marginsNarrow"], ["wide", "print.marginsWide"], ["custom", "print.custom"]];
const fieldNames: [Field, MessageKey][] = [["page", "print.pageNumbers"], ["title", "print.workbookTitle"], ["sheet", "print.sheetName"], ["date", "print.date"], ["time", "print.time"]];
const zooms = [0.5, 0.75, 1, 1.25, 1.5, 2, 3];
const LETTER: Size = { width: 612, height: 792 };
const GAP = 24;

/** How large the pages are drawn in the room beside the choices: the first whole in view, at the zoom chosen. */
const scaleOf = (room: Room, first: Size, zoom: number) => Math.max(0.1, Math.min((room.tall - 48) / first.height, (room.wide - 64) / first.width)) * zoom;

/** The places of the pages in view with the list scrolled to `top`, a few at most. */
function pagesInView(sizes: Size[], scale: number, top: number, tall: number): number[] {
  const seen: number[] = [];
  for (let at = 0, y = 0; at < sizes.length && y < top + tall && seen.length < 4; y += sizes[at].height * scale + GAP, at += 1) {
    if (y + sizes[at].height * scale > top) seen.push(at);
  }
  return seen;
}

export function PrintSettings({ control, pdf, hold, keeping = false, onPrint, onClose }: {
  /** The engine with the workbook open; null while it is still opening, the screen up meanwhile. */
  control: Control | null;
  /** What is printed as a PDF, with the settings the sheets have now. */
  pdf: (what: PrintedPart) => Promise<Uint8Array>;
  /** Told what takes the settings back as they are first tried, and null once they are settled: the editor saves none of them between. */
  hold: (takeBack: (() => Promise<void>) | null) => Promise<void>;
  /** Opened to export, the PDF kept as a file: its head and its choice of what say so. */
  keeping?: boolean;
  /** Given the pages chosen, to print or to keep. */
  onPrint: (bytes: Uint8Array) => void;
  onClose: () => void;
}) {
  const [what, setWhat] = useState<Printed>("active");
  const [setup, setSetup] = useState<Setup | null>(null);
  const [chosen, setChosen] = useState("");
  const [frozen, setFrozen] = useState<{ rows: string | null; columns: string | null }>({ rows: null, columns: null });
  const [pages, setPages] = useState<Pages | null>(null);
  const [failed, setFailed] = useState(false);
  const [zoom, setZoom] = useState(1);
  const [open, setOpen] = useState<"look" | "header" | null>(null);
  const [customMargins, setCustomMargins] = useState(false);
  const [customScale, setCustomScale] = useState(false);
  const [writing, setWriting] = useState(false);
  // Set custom page breaks, over the screen (PageBreaks.tsx), with the breaks and the scale it opens with.
  const [breakingAt, setBreakingAt] = useState<Breaks | null>(null);
  /** What was chosen here, put on the sheets printed; how many steps of the engine's undo stand for it, the reading of a sheet's settings one too; and the sheets there are. */
  const changes = useRef<Record<string, unknown>>({});
  const steps = useRef(0);
  /** The page breaks chosen for the sheet shown, and those turned off, which turning them on has back. */
  const breaks = useRef<object>({});
  const heldBreaks = useRef<Breaks | null>(null);
  const sheets = useRef<{ all: Sheet[]; active: number }>({ all: [], active: 0 });
  const doing = useRef<Promise<unknown>>(Promise.resolve());
  const asked = useRef(0);
  const shown = useRef(true);
  const box = useRef<HTMLDivElement>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const [room, setRoom] = useState<Room | null>(null);
  const roomNow = useRef<Room | null>(null);
  const zoomNow = useRef(zoom);
  zoomNow.current = zoom;
  // The room the pages have, known before the screen shows, so that they show in their first frame.
  useLayoutEffect(() => {
    const at = scroller.current;
    if (!at) return;
    const measure = () => {
      const style = getComputedStyle(at);
      const now = { wide: at.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight), tall: at.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom) };
      roomNow.current = now;
      setRoom((was) => (was?.wide === now.wide && was.tall === now.tall ? was : now));
    };
    measure();
    const fit = new ResizeObserver(measure);
    fit.observe(at);
    return () => fit.disconnect();
  }, [writing, breakingAt]);
  /** The pages that show where the list stands, drawn now. */
  const drawnInView = useCallback(async (made: Drawable, sizes: Size[]) => {
    const drawn = new Map<number, HTMLCanvasElement>();
    const room = roomNow.current;
    if (!room || !sizes.length) return drawn;
    const scale = scaleOf(room, sizes[0], zoomNow.current);
    for (const at of pagesInView(sizes, scale, scroller.current?.scrollTop ?? 0, room.tall)) {
      const page = await drawAside(made, at + 1, sizes[at].width * scale * window.devicePixelRatio).catch(() => null);
      if (page) drawn.set(at, page);
    }
    return drawn;
  }, []);
  useEffect(() => void ((setup || !control) && box.current?.focus()), [writing, breakingAt, Boolean(setup), control]); // eslint-disable-line react-hooks/exhaustive-deps

  /** The sheets printed, by their places. */
  const printedSheets = (printed: Printed): number[] =>
    printed === "all" ? sheets.current.all.flatMap(({ visibility }, at) => (visibility === "Visible" || !visibility ? [at] : [])) : [sheets.current.active];
  /** Has the sheets as they were, and puts what is chosen on the ones printed. */
  const put = useCallback((printed: Printed): Call[] => {
    const on = printedSheets(printed);
    const back = Array.from({ length: steps.current }, (): Call => ["edit.undo"]);
    const chosen = on.flatMap((sheet): Call[] => {
      const own = { ...changes.current, ...(sheet === sheets.current.active ? breaks.current : {}) };
      return Object.keys(own).length ? [["pageLayout.pageSetup", { sheet, ...own }]] : [];
    });
    steps.current = chosen.length;
    return [...back, ...chosen];
  }, []);
  /** Puts it there and draws the pages; of several asked for at once only the last. */
  const draw = useCallback((printed: Printed, cells: string) => {
    if (!control) return;
    const mine = (asked.current += 1);
    doing.current = doing.current.then(async () => {
      if (mine !== asked.current || !shown.current) return;
      const calls = put(printed);
      const on = printedSheets(printed);
      steps.current += on.length;
      const read = (await together(control, [...calls, ...on.map((sheet): Call => ["pageLayout.pageSetup", { sheet }])])).slice(calls.length) as Setup[];
      const now = read.flatMap((one, at): Call[] => {
        const [header, footer] = [dated(one.header), dated(one.footer)];
        return header === one.header && footer === one.footer ? [] : [["pageLayout.pageSetup", { sheet: on[at], header, footer }]];
      });
      steps.current += now.length;
      await together(control, now);
      setSetup(read[on.indexOf(sheets.current.active)]);
      const given = printed === "range" ? { range: cells } : { sheets: printed };
      const { pageList } = (await control.execute("file.printPreview", given)) as { pageList: { width: number; height: number }[] };
      const bytes = await pdf(printed === "range" ? { range: cells } : printed);
      const made = await readPdf(bytes);
      const drawn = shown.current && mine === asked.current ? await drawnInView(made, pageList) : null;
      if (!drawn || !shown.current || mine !== asked.current) return void made.loadingTask.destroy();
      setFailed(false);
      setPages((before) => (void before?.pdf.loadingTask.destroy(), { pdf: made, bytes, sizes: pageList, drawn }));
    }).catch(() => shown.current && mine === asked.current && (setFailed(true), setPages(null)));
  }, [control, pdf, put, drawnInView]);
  const close = useRef(onClose);
  close.current = onClose;
  /** Has the sheets as they were before this was opened, and closes it. */
  const cancel = useCallback(() => {
    shown.current = false;
    const back = async () => control && together(control, Array.from({ length: steps.current }, (): Call => ["edit.undo"])).then(() => void (steps.current = 0));
    return (doing.current = doing.current.then(back).catch(() => undefined)).then(() => close.current());
  }, [control]);
  useEffect(() => {
    if (!control) return;
    shown.current = true;
    void (async () => {
      // The keys stay in the sheet till then, where a cell being written is entered by them.
      await hold(cancel);
      if (!shown.current) return;
      const { sheets: all, activeSheet, selection } = (await control.execute("document.inspect")) as { sheets: Sheet[]; activeSheet: number; selection: string };
      sheets.current = { all, active: activeSheet };
      setChosen(selection);
      setFrozen(frozenOf(all[activeSheet]?.freeze));
      draw("active", selection);
    })().catch(() => setFailed(true));
    return () => {
      shown.current = false;
      void hold(null);
    };
  }, [control, draw, cancel, hold]);

  const change = (next: object) => {
    Object.assign(changes.current, next);
    draw(what, chosen);
  };
  /** The pages the sheet shown has with breaks tried in it, in place of what was tried before: at once after it. */
  const pagesWith = useCallback((tried: Breaks): Promise<PageList> => {
    asked.current += 1;
    const pages = doing.current.then(async () => {
      if (!control) return [];
      breaks.current = breaking(tried);
      await together(control, put("active"));
      return ((await control.execute("file.printPreview", { sheets: "active" })) as { pageList: PageList }).pageList;
    });
    doing.current = pages.catch(() => undefined);
    return pages;
  }, [control, put]);
  const setBreaks = (next: Breaks | null) => {
    breaks.current = next ? breaking(next) : unbroken;
    draw(what, chosen);
  };
  const choose = (next: Printed) => (setWhat(next), draw(next, chosen));
  const next = () => {
    if (!control || !pages) return;
    void doing.current.then(() => together(control, put(what))).catch(() => undefined).then(() => (onPrint(pages.bytes), onClose()));
  };
  if (writing && setup) return <HeaderFields setup={setup} onClose={() => setWriting(false)} onDone={(words) => (setWriting(false), change(words))} />;
  const breaksNow: Breaks | null = setup && broken(setup) ? { rows: setup.row_breaks, columns: setup.col_breaks, scale: Math.round(setup.scale) } : null;
  if (breakingAt && setup && control) {
    const before = breaksNow ? breaking(breaksNow) : breaks.current;
    return <PageBreaks control={control} name={sheets.current.all[sheets.current.active].name} active={sheets.current.active} start={breakingAt} pagesWith={pagesWith}
      onCancel={() => (setBreakingAt(null), (breaks.current = before), draw(what, chosen))}
      onDone={(next) => (setBreakingAt(null), setCustomScale(false), setBreaks(next.rows.length + next.columns.length ? next : null))} />;
  }
  /** Turned off, the pages are as wide as the paper; turned on, the breaks they had are back. */
  const turnBreaks = (on: boolean, way: Scaling = "width", percent = 100) => {
    if (on) return heldBreaks.current ? setBreaks(heldBreaks.current) : setBreakingAt({ rows: [], columns: [], scale: Math.round(setup?.scale ?? 100) });
    heldBreaks.current = breaksNow;
    Object.assign(changes.current, scaled(way, percent));
    setBreaks(null);
  };
  const margins = setup && (customMargins ? "custom" : marginsOf(setup));
  const scaling = setup && (breaksNow ? "breaks" : customScale ? "custom" : scalingOf(setup));
  return (
    <div className="print-settings" ref={box} tabIndex={-1} role="dialog" aria-modal="true" aria-labelledby="print-title" onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), void cancel())}>
      <header>
        <h2 id="print-title">{t("print.title")}</h2>
        <span role="status">{pages ? t("print.pages", { n: pages.sizes.length, count: pages.sizes.length }) : failed ? "" : t("app.loading")}</span>
        <button type="button" onClick={() => void cancel()}>{t("home.cancel")}</button>
        <button type="button" className="go" disabled={!pages} onClick={next}>{t(keeping ? "print.export" : "print.next")}</button>
      </header>
      <div className="print-pages">
        <div className="print-scroll" ref={scroller} tabIndex={0} aria-label={t("print.title")}>
          {failed && <p className="print-failed" role="alert">{t("print.failed")}</p>}
          {pages && setup && room && <PagesShown pages={pages} scale={scaleOf(room, pages.sizes[0] ?? LETTER, zoom)} margins={margins === "custom" ? setup.margins : null}
            onMargin={(side, inches) => change({ margins: { ...marginsNow(setup), [side]: inches } })} />}
        </div>
        <div className="print-zoom">
          <button type="button" aria-label={t("print.zoomIn")} title={t("print.zoomIn")} disabled={zoom === zooms.at(-1)} onClick={() => setZoom(zooms[zooms.indexOf(zoom) + 1])}><PlusIcon /></button>
          <button type="button" aria-label={t("print.zoomOut")} title={t("print.zoomOut")} disabled={zoom === zooms[0]} onClick={() => setZoom(zooms[zooms.indexOf(zoom) - 1])}><span aria-hidden="true">−</span></button>
        </div>
      </div>
      <div className="print-panel">
        {setup && margins && scaling && (
          <>
            <Choice label={t(keeping ? "print.export" : "print.what")} value={what} onChoose={choose}
              choices={[["active", t("print.thisSheet")], ["all", t("print.workbook")], ["range", t("print.chosen", { range: chosen })]]} />
            <Choice label={t("print.paper")} value={papers.find(({ paper }) => paper === setup.paper)?.paper ?? setup.paper} onChoose={(paper) => change({ paper })}
              choices={[...(papers.some(({ paper }) => paper === setup.paper) ? [] : [[setup.paper, setup.paper] as [string, string]]),
                ...papers.map(({ paper, name, wide, tall }): [string, string] => [paper, t("print.paperSize", { name, wide: inTenths(wide), tall: inTenths(tall) })])]} />
            <fieldset className="print-turn">
              <legend>{t("print.orientation")}</legend>
              {(["landscape", "portrait"] as const).map((way) => (
                <label key={way}><input type="radio" name="print-turn" checked={setup.orientation.toLowerCase() === way} onChange={() => change({ orientation: way })} />{t(`print.${way}`)}</label>
              ))}
            </fieldset>
            <div className="print-scale">
              <Choice<Scaling | "breaks"> label={t("print.scale")} value={scaling}
                choices={[...scalings.map(([way, label]): [Scaling, string] => [way, t(label)]), ...(breaksNow ? [["breaks", t("print.fitBreaks", { percent: breaksNow.scale })] as ["breaks", string]] : [])]}
                onChoose={(way) => {
                  if (way === "breaks") return;
                  setCustomScale(way === "custom");
                  if (breaksNow) turnBreaks(false, way, breaksNow.scale);
                  else change(scaled(way, Math.round(setup.scale)));
                }} />
              {scaling === "custom" && <Percent value={Math.round(setup.scale)} onSet={(percent) => change(scaled("custom", percent))} />}
            </div>
            <Choice label={t("print.margins")} value={margins} choices={marginNames.map(([name, label]) => [name, t(label)])}
              onChoose={(name) => (setCustomMargins(name === "custom"), name !== "custom" && change(marginSet(name)))} />
            {breaksNow || heldBreaks.current ? (
              <div className="print-breaks">
                <label>{t("print.breaksOn")}<input type="checkbox" role="switch" className="switch" checked={breaksNow !== null} onChange={(event) => turnBreaks(event.target.checked)} /></label>
                <button type="button" className="print-link" disabled={!breaksNow} onClick={() => setBreakingAt(breaksNow)}>{t("print.breaksEdit")}</button>
              </div>
            ) : (
              <button type="button" className="print-link" onClick={() => setBreakingAt({ rows: [], columns: [], scale: Math.round(setup.scale) })}>{t("print.breaks")}</button>
            )}
            <Part title={t("print.look")} open={open === "look"} onOpen={() => setOpen(open === "look" ? null : "look")}>
              <Check label={t("print.gridlines")} on={setup.gridlines} onChange={(gridlines) => change({ gridlines })} />
              <Choice label={t("print.order")} value={setup.page_order} choices={[["downThenOver", t("print.down")], ["overThenDown", t("print.over")]]} onChoose={(pageOrder) => change({ pageOrder })} />
              <div className="print-align">
                <Choice label={t("print.across")} value={setup.center_h ? "center" : "start"} choices={[["start", t("print.left")], ["center", t("print.center")]]} onChoose={(at) => change({ centerH: at === "center" })} />
                <Choice label={t("print.downPage")} value={setup.center_v ? "center" : "start"} choices={[["start", t("print.top")], ["center", t("print.middle")]]} onChoose={(at) => change({ centerV: at === "center" })} />
              </div>
            </Part>
            <Part title={t("print.headers")} open={open === "header"} onOpen={() => setOpen(open === "header" ? null : "header")}>
              {fieldNames.map(([field, label]) => <Check key={field} label={t(label)} on={hasField(setup, field)} onChange={(on) => change(withField(setup, field, on))} />)}
              <button type="button" className="print-link" onClick={() => setWriting(true)}>{t("print.fields")}</button>
              <h3>{t("print.titles")}</h3>
              {!frozen.rows && !frozen.columns && <p>{t("print.titlesHow")}</p>}
              <Check label={t("print.titleRows")} on={setup.title_rows !== null} disabled={!frozen.rows} onChange={(on) => change({ titleRows: on ? frozen.rows : "" })} />
              <Check label={t("print.titleColumns")} on={setup.title_cols !== null} disabled={!frozen.columns} onChange={(on) => change({ titleCols: on ? frozen.columns : "" })} />
            </Part>
          </>
        )}
      </div>
    </div>
  );
}

const marginsNow = ({ margins }: Setup): Record<Side, number> => Object.fromEntries(sideNames.map((side, at) => [side, margins[at]])) as Record<Side, number>;

/** The pages one under another, the first whole in view; over it, with margins of one's own, where they run and how wide each is. */
function PagesShown({ pages, scale, margins, onMargin }: { pages: Pages; scale: number; margins: number[] | null; onMargin: (side: Side, inches: number) => void }) {
  return (
    <>
      {pages.sizes.map(({ width, height }, at) => (
        <div key={at} className="print-page" style={{ width: width * scale, height: height * scale }}>
          <PageDrawn pdf={pages.pdf} number={at + 1} wide={width * scale} ready={pages.drawn.get(at)} />
          {at === 0 && margins && <MarginsShown margins={margins} width={width} height={height} scale={scale} onMargin={onMargin} />}
        </div>
      ))}
    </>
  );
}

/** A page: drawn before it showed where it was in view, else as it comes near. */
function PageDrawn({ pdf, number, wide, ready }: { pdf: Drawable; number: number; wide: number; ready?: HTMLCanvasElement }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  useLayoutEffect(() => void (ready && canvas.current && putDrawn(canvas.current, ready)), [ready]);
  useEffect(() => {
    // Drawn as wide as it shows, it needs no other drawing.
    if (ready && Math.abs(ready.width - wide * window.devicePixelRatio) <= 1) return;
    const seen = new IntersectionObserver(([{ isIntersecting }]) => {
      if (!isIntersecting || !canvas.current) return;
      seen.disconnect();
      void drawPage(pdf, number, canvas.current).catch(() => undefined);
    }, { rootMargin: "400px" });
    seen.observe(canvas.current!);
    return () => seen.disconnect();
  }, [pdf, number, wide, ready]);
  return <canvas ref={canvas} role="img" aria-label={t("print.page", { n: number })} />;
}

const perInch = 72;
function MarginsShown({ margins, width, height, scale, onMargin }: { margins: number[]; width: number; height: number; scale: number; onMargin: (side: Side, inches: number) => void }) {
  const [left, right, top, bottom] = margins.map((inches) => inches * perInch * scale);
  const line: Record<Side, object> = { left: { left }, right: { left: width * scale - right }, top: { top }, bottom: { top: height * scale - bottom } };
  const box: Record<Side, object> = { left: { left }, right: { right }, top: { top }, bottom: { bottom } };
  return (
    <>
      {sideNames.map((side) => <i key={side} className={`print-margin ${side}`} style={line[side]} />)}
      {sideNames.map((side, at) => (
        <label key={side} className={`print-margin-of ${side}`} style={box[side]}>
          <span>{t(`print.side.${side}`)}</span>
          <Length value={margins[at]} onSet={(inches) => onMargin(side, inches)} />
        </label>
      ))}
    </>
  );
}

/** A field whose words are taken as it is left or Enter is pressed, and put back where they are none. */
function Taken({ shown, label, take }: { shown: string; label?: string; take: (written: string) => boolean }) {
  const [text, setText] = useState(shown);
  useEffect(() => setText(shown), [shown]);
  const leave = () => text !== shown && !take(text) && setText(shown);
  return (
    <input value={text} aria-label={label} onFocus={(event) => event.target.select()} onChange={(event) => setText(event.target.value)}
      onBlur={leave} onKeyDown={(event) => entered(event) && leave()} />
  );
}
function Length({ value, onSet }: { value: number; onSet: (inches: number) => void }) {
  return <Taken shown={centimetres(value)} take={(words) => {
    const inches = inchesOf(words);
    if (inches !== null) onSet(inches);
    return inches !== null;
  }} />;
}
function Percent({ value, onSet }: { value: number; onSet: (percent: number) => void }) {
  return (
    <label className="print-percent"><span>{t("print.percent")}</span>
      <Taken shown={`${value}%`} take={(words) => {
        const percent = Math.round(Number(words.replace("%", "").trim()));
        const good = Boolean(words.trim()) && percent >= 10 && percent <= 400;
        if (good) onSet(percent);
        return good;
      }} />
    </label>
  );
}

function Choice<Value extends string>({ label, value, choices, onChoose }: {
  label: string; value: Value; choices: [Value, string][]; onChoose: (value: Value) => void;
}) {
  return (
    <label className="print-choice">
      <span>{label}</span>
      <span className="print-select">
        <select value={value} onChange={(event) => onChoose(event.target.value as Value)}>
          {choices.map(([one, name]) => <option key={one} value={one}>{name}</option>)}
        </select>
        <CaretDownIcon size={16} />
      </span>
    </label>
  );
}
function Check({ label, on, disabled, onChange }: { label: string; on: boolean; disabled?: boolean; onChange: (on: boolean) => void }) {
  return <label className="print-check"><input type="checkbox" checked={on} disabled={disabled} onChange={(event) => onChange(event.target.checked)} />{label}</label>;
}
function Part({ title, open, onOpen, children }: { title: string; open: boolean; onOpen: () => void; children: ReactNode }) {
  return (
    <section className="print-part">
      <button type="button" aria-expanded={open} onClick={onOpen}>{title}{open ? <CaretUpIcon size={18} /> : <CaretDownIcon size={18} />}</button>
      {open && <div>{children}</div>}
    </section>
  );
}

/** Edit custom fields: the header's and the footer's three parts each, written where they stand on the page. */
function HeaderFields({ setup, onClose, onDone }: { setup: Setup; onClose: () => void; onDone: (words: object) => void }) {
  const was = { header: partsOf(setup.header), footer: partsOf(setup.footer) };
  const [words, setWords] = useState({ header: was.header.map(written), footer: was.footer.map(written) });
  const done = () => {
    const made = (where: "header" | "footer") => joined(words[where].map((text, at) => (text === written(was[where][at]) ? was[where][at] : asFields(text))));
    onDone({ header: made("header"), footer: made("footer") });
  };
  const row = (where: "header" | "footer") => (
    <div className={`print-row ${where}`}>
      {(["left", "center", "right"] as const).map((side, at) => (
        <input key={side} value={words[where][at]} placeholder={t("print.addText")} aria-label={joinSentences([t(where === "header" ? "print.header" : "print.footer"), t(`print.${side}`)])}
          onChange={(event) => setWords({ ...words, [where]: words[where].map((text, n) => (n === at ? event.target.value : text)) })} />
      ))}
    </div>
  );
  return (
    <div className="print-settings writing" role="dialog" aria-modal="true" aria-label={t("print.fields")} onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
      <header>
        <button type="button" className="back" onClick={onClose}><ArrowLeftIcon size={18} />{t("home.cancel")}</button>
        <button type="button" className="go" onClick={done}>{t("print.done")}</button>
      </header>
      <div className="print-pages"><div className="print-sketch">{row("header")}<p>{t("print.content")}</p>{row("footer")}</div></div>
    </div>
  );
}
