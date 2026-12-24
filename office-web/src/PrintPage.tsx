// The editor's engine with a file open in it, for a page that only reads the
// file, to print it from as the file's editors do. That page opens this in a
// frame out of sight, at /office/<kind>/d/<file>/print, and hands it the file
// it reads (printer.ts): nothing is asked of the drive here, no lock is
// taken, and what a print has the engine do to the file, such as a sheet's
// paper and margins, goes with the frame. A copy of the file the engine makes
// in another format, for one who reads it to download, is handed to that page.
import { useEffect, useRef } from "react";
import { engineBase, engineCanDraw, openInEngine, type EngineControl, type Kind } from "./engine";
import type { PrintedPart } from "./printing";
import { takeContentLocale } from "./sheetFileLocale";

/** `locale`: a workbook's own, "none" for none (sheetFileLocale.ts): what it is worked out in is the file's, whoever prints it. */
export type Printed = { kind: Kind; name: string; bytes: Uint8Array; language: string; locale?: string };
/** How much of the engine, or of the file's fonts, has come, in bytes. */
export type Coming = (what: "engine" | "fonts", come: number, there: number) => void;
export type Opened = { control: EngineControl; pdf: (what: PrintedPart) => Promise<Uint8Array> };
/** The frame's page as the one that opened it finds it, once it says it is there ({ leafenOffice: "prints" }). */
/** A copy of the file the engine made in another format, by its name. */
export type Made = (name: string, bytes: ArrayBuffer | Uint8Array) => void;
export type PrintFrame = Window & { leafenPrints?: (file: Printed, coming: Coming, made?: Made) => Promise<Opened> };

export function PrintPage({ fileId }: { fileId: string }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    (window as PrintFrame).leafenPrints = async ({ kind, name, bytes, language, locale }, coming, made) => {
      const base = await engineBase();
      if (!base || !canvas.current || !(await engineCanDraw(base))) throw new Error("the file can't be printed by its editor here");
      const nothing = () => undefined;
      takeContentLocale(locale);
      // An engine takes bytes of its own page alone.
      const { control, pdf } = await openInEngine(base, kind, canvas.current, name, new Uint8Array(bytes), { locale: language, theme: "light", author: "" }, {
        // The file itself is never saved from here; one in another format, or an export, is the reader's.
        save: (saved) => {
          const ending = /\.([a-z0-9]+)$/iu.exec(String(saved.name ?? ""))?.[1]?.toLowerCase();
          if (saved.bytes && (saved.export || ending !== kind)) made?.(String(saved.name).split(/[\\/]/u).pop() ?? "", saved.bytes);
        },
        dirty: nothing, typing: nothing, another: nothing, opened: nothing,
        engine: (come, there) => coming("engine", come, there), fonts: (come, there) => coming("fonts", come, there),
      });
      return { control, pdf };
    };
    window.parent.postMessage({ leafenOffice: "prints", fileId }, window.location.origin);
  }, [fileId]);
  return <div className="picture-page"><canvas ref={canvas} /></div>;
}
