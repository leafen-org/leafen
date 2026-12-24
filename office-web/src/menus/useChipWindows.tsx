// Smart chips' windows over an editor (smartChips.ts): the box to pick a
// person, a file or a space in, the dropdown's options, and the side sheets
// of a document's variables and a sheet's data extraction; and a
// presentation's audience questions over its slideshow and their history. It also tells
// the menus what chip the person is at — the column type a table's cell has,
// the person a sheet's cell names — and a person's or a file's chip waiting to
// be filled, pressed, opens the box to fill it. Each takes the keys as it
// opens, and they go back to the document as it closes (keysBack.ts).
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { ScreenFault } from "@leafen/shared-web/reportIssue";
import type { Kind } from "../engine";
import { AccessPanel } from "../AccessPanel";
import { presentationHere } from "../audience";
import { AudienceShow } from "../AudienceShow";
import { ExtractPanel } from "../ExtractPanel";
import { QuestionsHistory } from "../QuestionsHistory";
import { TemplatesPanel } from "../TemplatesPanel";
import { CleanupPanel, ColumnStats } from "../SheetPanels";
import { ThemeColours } from "../ThemeColours";
import { ChartImport } from "../ChartImport";
import { fileHere, linkChart, putChart } from "../chartLinks";
import { LinkedObjects } from "../LinkedObjects";
import { MotionPanel } from "../MotionPanel";
import { ChartEditor } from "../ChartEditor";
import { keysToPanel } from "../PanelParts";
import { PrebuiltTables } from "../PrebuiltTables";
import { RulesPanel } from "../RulesPanel";
import { SheetThemes } from "../SheetThemes";
import { SlideThemes } from "../SlideThemes";
import { SlidesPreview } from "../SlidesPreview";
import { GuidesWindow } from "./GuidesWindow";
import type { AsIf } from "../changesPreview";
import { EditorReview } from "../EditorReview";
import { t } from "../i18n";
import { toastFor } from "../motion";
import { whyNot } from "../protectedSheet";
import { startWith } from "../startWith";
import { rangeOf } from "./sheetCells";
import { VariablesPanel } from "../VariablesPanel";
import type { Control as Engine } from "../engineCalls";
import { asOne } from "../pageEngine";
import { ChipPicker } from "./ChipPicker";
import { kindOf } from "./chipColumns";
import { controlHere } from "./controls";
import { columnKindAt, metControl } from "./typedColumns";
import { personOf, type Chip, type ChipKind } from "./chipSources";
import { DropdownWindow } from "./DropdownWindow";
import { layoutsFrom } from "./slideLayouts";
import { lookOf, tellColumn, tellPerson } from "./smartChips";
import type { Ask, ChipWindows, DriveFile, Here } from "./types";
import "./chips.css";

type Control = Engine & { uiInspect?: () => Promise<unknown> };
type Panel = "variables" | "extract" | "questions" | "templates" | "columnStats" | "cleanup" | "themeColours" | "linkedObjects" | "prebuilt" | "chart" | "themes" | "rules" | "motion" | "transition" | "animation" | "accessibility";
/** A presentation's Motion side sheet, by what it is opened at. */
const motions: Panel[] = ["motion", "transition", "animation"];

export function useChipWindows({ control, kind, here, ask, again, bytes, onPanel }: {
  control: Control | null;
  /** The file as last saved: what a document's suggestions are counted in (EditorReview.tsx). */
  bytes: () => Uint8Array | null;
  kind: Kind | null;
  here: Here;
  ask: (window: Ask) => void;
  /** Looks where the person is again, after the file has changed. */
  again: () => void;
  /** A side sheet is being opened (useMenus.tsx). */
  onPanel?: () => void;
}): { chips: ChipWindows | null; over: ReactNode; panel: ReactNode; /** How Review suggested edits previews the document, if it does. */ asIf: AsIf | null } {
  const [picking, setPicking] = useState<{ kind: ChipKind; then: (chip: Chip) => unknown } | null>(null);
  const [dropping, setDropping] = useState<{ then: (items: string[]) => unknown } | null>(null);
  const [panel, setPanel] = useState<Panel | null>(null);
  // Column stats and Cleanup suggestions are of the sheet they were opened on, and stand beside no other.
  const [panelSheet, setPanelSheet] = useState<unknown>(null);
  const hereNow = useRef(here);
  hereNow.current = here;
  const sheetNow = here.view.sheet;
  const [windowed, setWindowed] = useState<"guides" | "review" | null>(null);
  const [asIf, setAsIf] = useState<AsIf | null>(null);
  const [importing, setImporting] = useState<{ file: DriveFile; bytes: Uint8Array; back: () => void } | null>(null);
  const [previewing, setPreviewing] = useState<{ make: (printed: object) => Promise<Uint8Array>; give: (bytes: Uint8Array) => void } | null>(null);
  const pressedAt = useRef<{ x: number; y: number } | null>(null);
  // What a side sheet did, said at the foot of the page; it stays as the sheet closes.
  const [told, setTold] = useState<{ words: string } | null>(null);
  useEffect(() => {
    if (!told) return;
    const gone = window.setTimeout(() => setTold(null), toastFor);
    return () => window.clearTimeout(gone);
  }, [told]);
  const engine = useCallback((command: string, params: object = {}) => (control ? control.execute(command, params) : Promise.reject(new Error("no editor"))), [control]);
  /** What the person asked for, refused by the engine: why, said at the foot of the page, as the menus' lines say it. */
  const refused = useCallback((error: unknown) => setTold({ words: t(whyNot(error)) }), []);

  // For one thing a press asks for, however many commands it takes: one undo (oneUndo.ts).
  const one = useCallback(() => {
    const at = control && asOne(control);
    return (command: string, params: object = {}) => (at ? at.execute(command, params) : Promise.reject(new Error("no editor")));
  }, [control]);

  // What its lists of layouts are pictured from.
  useEffect(() => {
    if (kind === "pptx") layoutsFrom(bytes);
  }, [kind, bytes]);
  // A presentation has one sheet beside its slides: this page's, or the engine's own (Format options, Background, Comments).
  const enginePane = kind === "pptx" ? here.view.pane : null;
  useEffect(() => {
    if (enginePane) setPanel(null);
  }, [enginePane]);
  // Its themes opened over its Motion: closed, they leave that.
  const panelNow = useRef(panel);
  panelNow.current = panel;
  const overMotion = useRef(false);
  /** How far the engine's play of the slide's animations is, in seconds. */
  const played = useCallback(async () => ((await control?.uiInspect?.()) as { animPreview?: { time?: number } | null } | null)?.animPreview?.time ?? null, [control]);

  const ofSheet = panel === "columnStats" || panel === "cleanup";
  const elsewhere = ofSheet && panelSheet !== sheetNow;
  useEffect(() => {
    if (!elsewhere) return;
    // The sheet may have been given another name, not left.
    let gone = false;
    void engine("document.inspect").then((book) => {
      const { sheets = [] } = (book ?? {}) as { sheets?: { name: string }[] };
      if (!gone && !sheets.some(({ name }) => name === panelSheet)) setPanelSheet(sheetNow);
    }, () => undefined);
    return () => {
      gone = true;
    };
  }, [elsewhere, panelSheet, sheetNow, engine]);

  // What the person is at, for the lines that check it: a table cell's column type, a sheet cell's person.
  useEffect(() => {
    if (!control || kind === "pptx") return;
    let gone = false;
    void (async () => {
      if (kind === "docx") {
        const { found, at } = here.table ? await controlHere(control) : { found: null, at: null };
        metControl(found);
        // A cell of words in a typed column tells no kind of its own: its column does (typedColumns.ts).
        const own = kindOf(found);
        if (!gone) tellColumn(own === "none" && at ? columnKindAt(at.path) : own);
        return;
      }
      const cell = (await control.execute("cell.get", {}).catch(() => null)) as { hyperlink?: { target?: string } | null; text?: string } | null;
      const email = /^mailto:(.+)$/iu.exec(cell?.hyperlink?.target ?? "")?.[1];
      const person = email ? await personOf(decodeURIComponent(email)) : null;
      if (!gone) tellPerson(person ? { chip: person, look: lookOf(person, cell?.text ?? "") } : null);
    })();
    return () => {
      gone = true;
    };
  }, [control, kind, here]);

  // A spreadsheet opened from File › New › Table: the table put in as it opens.
  useEffect(() => {
    if (control && kind === "xlsx" && startWith() === "table") void control.execute("insert.table", {}).catch(() => undefined).then(again);
  }, [control, kind, again]);

  // A chart pressed twice: its editor.
  useEffect(() => {
    if (!control || kind !== "xlsx") return;
    const twice = (event: MouseEvent) => {
      if (!(event.target instanceof HTMLCanvasElement) || event.button !== 0) return;
      void (control.uiInspect?.() ?? Promise.resolve(null)).then((seen) => typeof (seen as { selectedChart?: unknown } | null)?.selectedChart === "number" && (onPanel?.(), setPanel("chart")), () => undefined);
    };
    document.addEventListener("dblclick", twice, true);
    return () => document.removeEventListener("dblclick", twice, true);
  }, [control, kind, onPanel]);

  // A person's or a file's chip waiting to be filled, pressed: the box to fill it, the chip put in its place.
  useEffect(() => {
    if (!control) return;
    const down = (event: PointerEvent) => {
      if (event.target instanceof HTMLCanvasElement) pressedAt.current = { x: event.clientX, y: event.clientY + 16 };
    };
    const up = (event: PointerEvent) => {
      if (kind !== "docx" || !(event.target instanceof HTMLCanvasElement) || event.button !== 0) return;
      window.setTimeout(() => void (async () => {
        const { found } = await controlHere(control);
        const waiting = found?.showingPlaceholder ? kindOf(found) : null;
        const chip = waiting === "person" || waiting === "file" ? waiting : null;
        if (!chip) return;
        setPicking({
          kind: chip,
          then: async (picked) => {
            const fill = one();
            try {
              await fill("developer.removeControl");
            } catch (error) {
              return refused(error);
            }
            // The chip waiting to be filled stays where the link isn't taken.
            await fill("insert.link", { url: picked.url, text: picked.name }).catch(async (error: unknown) => {
              await control.execute("edit.undo", {}).catch(() => undefined);
              refused(error);
            });
          },
        });
      })(), 60);
    };
    document.addEventListener("pointerdown", down, true);
    document.addEventListener("pointerup", up, true);
    return () => {
      document.removeEventListener("pointerdown", down, true);
      document.removeEventListener("pointerup", up, true);
    };
  }, [control, kind, one, refused]);

  const chips = useMemo((): ChipWindows | null => (control ? {
    pick: (chipKind, then) => setPicking({ kind: chipKind, then }),
    dropdown: (then) => setDropping({ then }),
    panel: (which) => {
      onPanel?.();
      if (panelNow.current !== which) overMotion.current = which === "themes" && panelNow.current !== null && motions.includes(panelNow.current);
      setPanel(which);
      setPanelSheet(hereNow.current.view.sheet);
      keysToPanel();
      if (kind === "pptx" && hereNow.current.view.pane) void control.execute("view.pane", { pane: null }).then(again, () => undefined);
    },
    window: (which) => setWindowed(which),
    importChart: (file, bytes, back) => setImporting({ file, bytes, back }),
    preview: (make, give) => setPreviewing({ make, give }),
    engine,
    person: personOf,
  } : null), [control, engine, kind, again, onPanel]);
  // The keys go back to the document as each closes (keysBack.ts).
  const close = (what: () => void) => () => what();
  const over = control && (
    <>
      {told && <div className="toast" role="status">{told.words}</div>}
      {picking && (
        <ChipPicker kind={picking.kind} control={control} at={kind === "xlsx" ? pressedAt.current : null} onClose={close(() => setPicking(null))}
          onPick={(chip) => {
            const then = picking.then;
            setPicking(null);
            void Promise.resolve(then(chip)).then(again);
          }} />
      )}
      {kind === "pptx" && presentationHere() && <AudienceShow control={control} fileId={presentationHere()!} />}
      {windowed === "guides" && kind === "pptx" && <GuidesWindow engine={engine} ran={again} onRefused={refused} onClose={close(() => setWindowed(null))} />}
      {windowed === "review" && kind === "docx" && <EditorReview run={engine} bytes={bytes} onAsIf={setAsIf} onClose={close(() => setWindowed(null))} />}
      {importing && (kind === "docx" || kind === "pptx") && (
        <ChartImport name={importing.file.name} bytes={importing.bytes} onClose={close(() => setImporting(null))}
          onBack={() => (setImporting(null), importing.back())}
          onImport={(chart, at, linked) => {
            setImporting(null);
            const fileId = fileHere();
            void putChart(one(), kind, chart)
              .then((anchor) => (linked && fileId ? linkChart(fileId, importing.file.id, at, anchor).catch(() => undefined) : undefined), refused)
              .then(again);
          }} />
      )}
      {previewing && kind === "pptx" && <SlidesPreview make={previewing.make} give={previewing.give} onClose={close(() => setPreviewing(null))} />}
      {dropping && <DropdownWindow onClose={close(() => setDropping(null))} onSave={(items) => void Promise.resolve(dropping.then(items)).then(again)} />}
    </>
  );
  const shown: ReactNode = !control || !panel || elsewhere ? null
    : panel === "variables" && kind === "docx" ? <VariablesPanel engine={engine} one={one} ask={ask} ran={again} tell={(words) => setTold({ words })} onClose={close(() => setPanel(null))} />
    : panel === "templates" && kind === "docx" ? <TemplatesPanel one={one} ran={again} onRefused={refused} onClose={close(() => setPanel(null))} />
    : panel === "columnStats" && kind === "xlsx" ? <ColumnStats engine={engine} column={rangeOf(here.view.selection).from[0]} seen={here} onClose={close(() => setPanel(null))} />
    : panel === "cleanup" && kind === "xlsx" ? <CleanupPanel engine={engine} seen={here} ran={again} onRefused={refused} onStats={() => setPanel("columnStats")} onClose={close(() => setPanel(null))} />
    : panel === "prebuilt" && kind === "xlsx" ? <PrebuiltTables one={one} ran={again} onRefused={refused} onClose={close(() => setPanel(null))} />
    : panel === "chart" && kind === "xlsx" ? <ChartEditor control={control} engine={engine} one={one} seen={here} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "themes" && kind === "xlsx" ? <SheetThemes engine={engine} seen={here} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "rules" && kind === "xlsx" ? <RulesPanel engine={engine} seen={here} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "extract" && kind === "xlsx" ? <ExtractPanel engine={engine} seen={here} ran={again} onClose={close(() => setPanel(null))} />
    : (panel === "motion" || panel === "transition" || panel === "animation") && kind === "pptx" && !here.view.master
      ? <MotionPanel engine={engine} playing={played} first={panel} seen={here} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "themes" && kind === "pptx" ? <SlideThemes engine={engine} seen={here} ran={again} onClose={close(() => setPanel(overMotion.current ? "motion" : null))} />
    : panel === "themeColours" && kind === "pptx" ? <ThemeColours engine={engine} ran={again} onRefused={refused} onClose={close(() => setPanel(null))} />
    : panel === "linkedObjects" && (kind === "docx" || kind === "pptx") && fileHere()
      ? <LinkedObjects engine={engine} fileId={fileHere()!} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "accessibility" && kind ? <AccessPanel kind={kind} engine={engine} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "questions" && kind === "pptx" && presentationHere() ? <QuestionsHistory fileId={presentationHere()!} onClose={close(() => setPanel(null))} />
    : null;
  // A side sheet that couldn't be drawn says so in its place: the file beside it stays open, and saves.
  const kept = shown && <ScreenFault key={panel} part="Office">{shown}</ScreenFault>;
  return { chips, over, panel: kept, asIf: windowed === "review" ? asIf : null };
}
