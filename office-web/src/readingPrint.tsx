// Printing for one who only reads the file — who may view or comment on it,
// or finds it held by someone else —: the same pages, and for a sheet the same
// Print settings, as its editors have. The file is open for it in an editor's
// engine out of sight (printer.ts), and what is chosen for a sheet is put in
// that engine's workbook alone: the file stays as it is. Where no engine runs —
// on a phone, in a browser that can't draw one — what is shown is printed as it
// stands (print.css). File › Download's other formats are made by that engine
// the same way, as the editors' are.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { engineComeWords } from "./coming";
import { download, downloadedAs, madeToDownload } from "./download";
import { megabytes, percentOf, type Kind } from "./engine";
import { t } from "./i18n";
import type { HomeKind } from "./kinds";
import { openPrinter, type Printer } from "./printer";
import { printPdf } from "./printPdf";
import { printSlides } from "./printSlides";
import { slideShown } from "./readingShow";
import { PrintSettings } from "./PrintSettings";
import { onPhone } from "./wopi";
import type { Do, Doing } from "./menus/types";

const homes: Record<Kind, HomeKind> = { docx: "document", xlsx: "spreadsheets", pptx: "presentation" };
/** Nothing is kept back while settings are tried: what they are tried in is saved nowhere. */
const holdNothing = async () => undefined;

/** Puts the engine's workbook on the sheet and the cell that the one read here shows. */
async function goWhereShown({ control }: Printer): Promise<void> {
  const name = document.querySelector('.office-stage > .sheets [role="tab"][aria-selected="true"]')?.textContent;
  const cell = document.querySelector<HTMLInputElement>(".office-stage > main .cellName")?.value;
  const { sheets } = (await control.execute("document.inspect")) as { sheets: { name: string }[] };
  const at = sheets.findIndex((sheet) => sheet.name === name);
  if (at >= 0) await control.execute("sheet.activate", { sheet: at });
  if (cell) await control.execute("selection.set", { range: cell, active: cell });
}

/**
 * What File › Download makes for one who only reads: the PDF, what a command answers with, the file saved with another ending —
 * and `into` a file made of that one, as a web page zipped or an EPUB of a document's —, or what one of the editors' own lines
 * makes of the engine and hands over (a deck's text, its slide shown as a JPEG).
 */
export type Kept = { pdf: true } | { command: string; params: object; ending: string }
  | { ending: string; into?: { ending: string; make: (bytes: Uint8Array, stem: string) => Uint8Array } } | { by: Do };

/** Prints what is shown as it stands; of a deck, all its slides; of a sheet, all the cells it uses, drawn first. */
function printShown(): void {
  const deck = document.querySelector<HTMLElement>(".office-stage > main.pptx:not([hidden])");
  const sheet = document.querySelector<HTMLElement & { sheetRead?: { drawUsed?: () => Promise<void> } }>(".office-stage > main.light:not([hidden])")?.sheetRead;
  if (deck) void printSlides(deck);
  else void Promise.resolve(sheet?.drawUsed?.()).finally(() => window.print());
}

export function useReadingPrint({ kind, fileId, name, language, bytes }: {
  kind: Kind | null;
  fileId: string;
  name: string;
  language: string;
  /** The file as it is read; null where the page hasn't it. */
  bytes: () => Uint8Array | null;
}): { print: () => void; keep: (what: Kept) => void; look: Look; bytes: () => Uint8Array | null; over: ReactNode } {
  const [said, setSaid] = useState("");
  /** A sheet's Print settings, up at once, its workbook in them once it is open. */
  const [settings, setSettings] = useState<{ printer: Printer | null } | null>(null);
  const going = useRef<AbortController | null>(null);
  const before = useRef<HTMLElement | null>(null);
  const end = useCallback(() => {
    going.current?.abort();
    going.current = null;
    setSaid("");
    setSettings(null);
    before.current?.focus({ preventScroll: true });
  }, []);
  useEffect(() => () => {
    going.current?.abort();
    going.current = null;
  }, [fileId]);
  const print = useCallback(() => {
    if (going.current) return;
    const file = bytes();
    if (!kind || !file || onPhone()) return printShown();
    const mine = (going.current = new AbortController());
    before.current = document.activeElement as HTMLElement | null;
    const sheet = kind === "xlsx";
    if (sheet) setSettings({ printer: null });
    else setSaid(t("print.making"));
    // The engine comes once in a browser, which can take longer than anyone waits without a word.
    const coming = (what: "engine" | "fonts", come: number, there: number) => {
      if (mine.signal.aborted) return;
      setSaid(come < there ? t(what === "engine" ? engineComeWords() : "editor.fontsCome", { come: megabytes(come), there: megabytes(there), percent: percentOf(come, there) }) : sheet ? "" : t("print.making"));
    };
    const titled = name.toLowerCase().endsWith(`.${kind}`) ? name : `${name}.${kind}`;
    void (async () => {
      const printer = await openPrinter(homes[kind], fileId, { kind, name: titled, bytes: file, language }, coming, mine.signal);
      if (!sheet) return printer.pdf("all");
      await goWhereShown(printer).catch(() => undefined);
      if (!mine.signal.aborted) setSettings({ printer });
      return null;
    })().then((made) => {
      if (!made || mine.signal.aborted) return;
      end();
      printPdf(made);
    }, () => {
      if (mine.signal.aborted) return;
      end();
      // Once what was over the page is off it.
      window.setTimeout(printShown);
    });
  }, [kind, fileId, name, language, bytes, end]);
  // Said a while, then gone, unless something else is said meanwhile.
  const notHere = useCallback(() => {
    const said = t("menu.notHere");
    setSaid(said);
    window.setTimeout(() => setSaid((now) => (now === said ? "" : now)), toldFor);
  }, []);
  const keep = useCallback((what: Kept) => {
    const file = bytes();
    if (going.current || !kind || !file) return;
    if (onPhone()) return notHere();
    const mine = (going.current = new AbortController());
    // Named as the editors' downloads are (download.ts): the file's whole name, the format's ending after.
    const stem = name;
    const titled = name.toLowerCase().endsWith(`.${kind}`) ? name : `${name}.${kind}`;
    setSaid(t("print.making"));
    const coming = (part: "engine" | "fonts", come: number, there: number) => {
      if (!mine.signal.aborted) setSaid(come < there ? t(part === "engine" ? engineComeWords() : "editor.fontsCome", { come: megabytes(come), there: megabytes(there), percent: percentOf(come, there) }) : t("print.making"));
    };
    let handed: (made: [string, Uint8Array]) => void = () => undefined;
    const saved = new Promise<[string, Uint8Array]>((done) => (handed = done));
    void (async (): Promise<[string, Uint8Array]> => {
      const printer = await openPrinter(homes[kind], fileId, { kind, name: titled, bytes: file, language }, coming, mine.signal, (named, made) => handed([named, made]));
      if ("pdf" in what) return [downloadedAs(stem, "pdf"), await printer.pdf("all")];
      if (kind === "pptx") await printer.control.execute("slide.go", { index: slideShown() }).catch(() => undefined);
      if ("by" in what) {
        // The editors' line, run on this engine: what it hands over is what is downloaded.
        let given: (made: [string, Uint8Array]) => void = () => undefined;
        const handed = new Promise<[string, Uint8Array]>((done) => (given = done));
        const run = (command: string, params?: object) => printer.control.execute(command, params);
        await what.by({ run, stem, give: (bytes: Uint8Array, ending: string) => given([downloadedAs(stem, ending), bytes]) } as unknown as Doing);
        return handed;
      }
      if (!("command" in what)) {
        await printer.control.execute("file.save", { path: `${stem}.${what.ending}` });
        const [named, made] = await saved;
        return what.into ? [downloadedAs(stem, what.into.ending), what.into.make(made, stem)] : [named, made];
      }
      const made = await madeToDownload((command, params) => printer.control.execute(command, params), stem, what.command, what.params, what.ending);
      if (!made) throw new Error("nothing made");
      return made;
    })().then(([named, made]) => {
      if (mine.signal.aborted) return;
      end();
      download(made, named);
    }, () => {
      if (mine.signal.aborted) return;
      end();
      notHere();
    });
  }, [kind, fileId, name, language, bytes, end, notHere]);
  // Something read of the file in that engine — a workbook's functions —, the engine's coming told meanwhile, then let go.
  const look = useCallback<Look>(async (work) => {
    const file = bytes();
    if (going.current || !kind || !file) return null;
    if (onPhone()) return (notHere(), null);
    const mine = (going.current = new AbortController());
    const titled = `${name.replace(new RegExp(`\\.${kind}$`, "iu"), "")}.${kind}`;
    const coming = (part: "engine" | "fonts", come: number, there: number) => {
      if (!mine.signal.aborted) setSaid(come < there ? t(part === "engine" ? engineComeWords() : "editor.fontsCome", { come: megabytes(come), there: megabytes(there), percent: percentOf(come, there) }) : "");
    };
    try {
      const printer = await openPrinter(homes[kind], fileId, { kind, name: titled, bytes: file, language }, coming, mine.signal);
      return await work(printer.control);
    } catch {
      if (!mine.signal.aborted) window.setTimeout(notHere);
      return null;
    } finally {
      // The engine is let go of; the focus stays where what was read is shown.
      mine.abort();
      if (going.current === mine) going.current = null;
      setSaid((now) => (now === t("menu.notHere") ? now : ""));
    }
  }, [kind, fileId, name, language, bytes, notHere]);
  return {
    print,
    keep,
    look,
    bytes,
    over: (
      <>
        {settings && <PrintSettings control={settings.printer?.control ?? null} pdf={settings.printer?.pdf ?? nothingYet} hold={holdNothing} onPrint={printPdf} onClose={end} />}
        {said && <div className="toast" role="status">{said}</div>}
      </>
    ),
  };
}

/** Reads something of the file in an editor's engine out of sight; null where it can't be had here. */
export type Look = <T>(work: (control: Printer["control"]) => Promise<T>) => Promise<T | null>;

/** How long a word that something can't be done here stays, in milliseconds. */
const toldFor = 4_000;
const nothingYet = () => Promise.reject(new Error("no file open"));
