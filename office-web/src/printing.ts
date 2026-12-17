// What an editor prints, and what is only being tried in its file meanwhile.
// A sheet's print settings are the workbook's own, put in it as they are
// chosen in their window (PrintSettings.tsx): till they are settled nothing
// saves by itself, what was unsaved before them having been taken first, and
// a save that can't wait has them taken back first.
import { useState } from "react";

/** What is printed: of a workbook the sheet shown, all of them, or the cells chosen; the whole of any other file. */
export type PrintedPart = "active" | "all" | { range: string };
type Opened = {
  pdf: (what: PrintedPart) => Promise<Uint8Array>;
  /** A file the engine makes of the one open, handed over under `path` (engine.ts). */
  made?: (path: string, command: string, params?: object) => Promise<Uint8Array>;
  /** Has what is unsaved handed over as it is now. */
  take: () => Promise<void>;
  /** Told once nothing is tried any more: what was settled may be a change. */
  settled: () => void;
};

export type Printing = {
  /** The file open in the editor. */
  of: (file: Opened) => void;
  /** The file as a PDF, as it stands. */
  pdf: (what: PrintedPart) => Promise<Uint8Array>;
  /** Another file the engine makes of it, as it stands. */
  made: (path: string, command: string, params?: object) => Promise<Uint8Array>;
  /** Whether something in the file is only being tried. */
  trying: () => boolean;
  /** Has what is being tried taken back. */
  takeBack: () => Promise<void>;
  /** Told, as something is first tried, what takes it back; null once it is settled. */
  hold: (takeBack: (() => Promise<void>) | null) => Promise<void>;
};

function printing(): Printing {
  let file: Opened | null = null;
  let tried: (() => Promise<void>) | null = null;
  let holds = 0;
  return {
    of: (opened) => void (file = opened),
    pdf: async (what) => {
      if (!file) throw new Error("no file open");
      return file.pdf(what);
    },
    made: async (path, command, params) => {
      if (!file?.made) throw new Error("no file open");
      return file.made(path, command, params);
    },
    trying: () => tried !== null,
    takeBack: async () => tried?.(),
    hold: async (takeBack) => {
      const mine = (holds += 1);
      if (takeBack) await file?.take().catch(() => undefined);
      // Closed before what was unsaved had been taken.
      if (mine !== holds) return;
      tried = takeBack;
      if (!takeBack) file?.settled();
    },
  };
}

/** An editor's printing, one for as long as it is on the page. */
export const usePrinting = (): Printing => useState(printing)[0];
