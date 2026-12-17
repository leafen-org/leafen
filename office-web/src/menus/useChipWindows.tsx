// Smart chips' windows over an editor (smartChips.ts): the box to pick a
// person, a file or a space in, the dropdown's options, and the side sheets
// of a document's variables and a sheet's data extraction; and a
// presentation's audience questions over its slideshow and their history. It also tells
// the menus what chip the person is at — the column type a table's cell has,
// the person a sheet's cell names — and, as the original's, a person's or a
// file's chip waiting to be filled, pressed, opens the box to fill it. Each
// takes the keys as it opens, and they go back to the document as it closes
// (keysBack.ts).
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import type { Kind } from "../engine";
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
import { PrebuiltTables } from "../PrebuiltTables";
import { SlidesPreview } from "../SlidesPreview";
import { GuidesWindow } from "./GuidesWindow";
import { startWith } from "../startWith";
import { rangeOf } from "./sheetsMore";
import { VariablesPanel } from "../VariablesPanel";
import { ChipPicker } from "./ChipPicker";
import { chipTags, kindOf } from "./chipColumns";
import { personOf, type Chip, type ChipKind } from "./chipSources";
import { DropdownWindow } from "./DropdownWindow";
import { lookOf, tellColumn, tellPerson } from "./smartChips";
import type { Ask, ChipWindows, DriveFile, Here } from "./types";
import "./chips.css";

type Control = { execute: (command: string, params?: object) => Promise<unknown>; uiInspect?: () => Promise<unknown> };
type Panel = "variables" | "extract" | "questions" | "templates" | "columnStats" | "cleanup" | "themeColours" | "linkedObjects" | "prebuilt";
type ControlFound = { tag?: string; showingPlaceholder?: boolean; type?: string };

export function useChipWindows({ control, kind, here, ask, again }: {
  control: Control | null;
  kind: Kind | null;
  here: Here;
  ask: (window: Ask) => void;
  /** Looks where the person is again, after the file has changed. */
  again: () => void;
}): { chips: ChipWindows | null; over: ReactNode; panel: ReactNode } {
  const [picking, setPicking] = useState<{ kind: ChipKind; then: (chip: Chip) => unknown } | null>(null);
  const [dropping, setDropping] = useState<{ then: (items: string[]) => unknown } | null>(null);
  const [panel, setPanel] = useState<Panel | null>(null);
  const [windowed, setWindowed] = useState<"guides" | null>(null);
  const [importing, setImporting] = useState<{ file: DriveFile; bytes: Uint8Array; back: () => void } | null>(null);
  const [previewing, setPreviewing] = useState<{ make: (printed: object) => Promise<Uint8Array>; give: (bytes: Uint8Array) => void } | null>(null);
  const pressedAt = useRef<{ x: number; y: number } | null>(null);
  const engine = useCallback((command: string, params: object = {}) => (control ? control.execute(command, params) : Promise.reject(new Error("no editor"))), [control]);

  // What the person is at, for the lines that check it: a table cell's column type, a sheet cell's person.
  useEffect(() => {
    if (!control || kind === "pptx") return;
    let gone = false;
    void (async () => {
      if (kind === "docx") {
        const found = here.table ? ((await control.execute("developer.control", {}).catch(() => null)) as ControlFound | null) : null;
        if (!gone) tellColumn(kindOf(found));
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

  // A person's or a file's chip waiting to be filled, pressed: the box to fill it, the chip put in its place.
  useEffect(() => {
    if (!control) return;
    const down = (event: PointerEvent) => {
      if (event.target instanceof HTMLCanvasElement) pressedAt.current = { x: event.clientX, y: event.clientY + 16 };
    };
    const up = (event: PointerEvent) => {
      if (kind !== "docx" || !(event.target instanceof HTMLCanvasElement) || event.button !== 0) return;
      window.setTimeout(() => void (async () => {
        const found = (await control.execute("developer.control", {}).catch(() => null)) as ControlFound | null;
        const chip = found?.showingPlaceholder ? (found.tag === chipTags.person ? "person" : found.tag === chipTags.file ? "file" : null) : null;
        if (!chip) return;
        setPicking({
          kind: chip,
          then: async (picked) => {
            await control.execute("developer.removeControl", {}).catch(() => undefined);
            await control.execute("insert.link", { url: picked.url, text: picked.name }).catch(() => undefined);
            again();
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
  }, [control, kind, again]);

  const chips = useMemo((): ChipWindows | null => (control ? {
    pick: (chipKind, then) => setPicking({ kind: chipKind, then }),
    dropdown: (then) => setDropping({ then }),
    panel: (which) => setPanel(which),
    window: (which) => setWindowed(which),
    importChart: (file, bytes, back) => setImporting({ file, bytes, back }),
    preview: (make, give) => setPreviewing({ make, give }),
    engine,
    person: personOf,
  } : null), [control, engine]);
  // The keys go back to the document as each closes (keysBack.ts).
  const close = (what: () => void) => () => what();
  const over = control && (
    <>
      {picking && (
        <ChipPicker kind={picking.kind} control={control} at={kind === "xlsx" ? pressedAt.current : null} onClose={close(() => setPicking(null))}
          onPick={(chip) => {
            const then = picking.then;
            setPicking(null);
            void Promise.resolve(then(chip)).then(again);
          }} />
      )}
      {kind === "pptx" && presentationHere() && <AudienceShow control={control} fileId={presentationHere()!} />}
      {windowed === "guides" && kind === "pptx" && <GuidesWindow engine={engine} ran={again} onClose={close(() => setWindowed(null))} />}
      {importing && (kind === "docx" || kind === "pptx") && (
        <ChartImport name={importing.file.name} bytes={importing.bytes} onClose={close(() => setImporting(null))}
          onBack={() => (setImporting(null), importing.back())}
          onImport={(chart, at, linked) => {
            setImporting(null);
            const fileId = fileHere();
            void putChart(engine, kind, chart)
              .then((anchor) => (linked && fileId ? linkChart(fileId, importing.file.id, at, anchor) : undefined))
              .catch(() => undefined).then(again);
          }} />
      )}
      {previewing && kind === "pptx" && <SlidesPreview make={previewing.make} give={previewing.give} onClose={close(() => setPreviewing(null))} />}
      {dropping && <DropdownWindow onClose={close(() => setDropping(null))} onSave={(items) => void Promise.resolve(dropping.then(items)).then(again)} />}
    </>
  );
  const shown: ReactNode = !control || !panel ? null
    : panel === "variables" && kind === "docx" ? <VariablesPanel engine={engine} ask={ask} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "templates" && kind === "docx" ? <TemplatesPanel engine={engine} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "columnStats" && kind === "xlsx" ? <ColumnStats engine={engine} column={rangeOf(here.view.selection).from[0]} onClose={close(() => setPanel(null))} />
    : panel === "cleanup" && kind === "xlsx" ? <CleanupPanel engine={engine} ran={again} onStats={() => setPanel("columnStats")} onClose={close(() => setPanel(null))} />
    : panel === "prebuilt" && kind === "xlsx" ? <PrebuiltTables engine={engine} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "extract" && kind === "xlsx" ? <ExtractPanel engine={engine} seen={here} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "themeColours" && kind === "pptx" ? <ThemeColours engine={engine} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "linkedObjects" && (kind === "docx" || kind === "pptx") && fileHere()
      ? <LinkedObjects engine={engine} fileId={fileHere()!} ran={again} onClose={close(() => setPanel(null))} />
    : panel === "questions" && kind === "pptx" && presentationHere() ? <QuestionsHistory fileId={presentationHere()!} onClose={close(() => setPanel(null))} />
    : null;
  return { chips, over, panel: shown };
}
