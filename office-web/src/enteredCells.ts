// The cells of a workbook entered and not in the drive yet, kept on this device. A save waits while a cell is being
// typed in, which saving would end (Editor.tsx), so whoever opens a cell and leaves it open has every cell entered before
// it unsaved until they finish it, and a browser or a computer that goes meanwhile would take them. The original saves
// each cell as it is entered. Here each is kept on the device as it is entered — its sheet, its place and what it holds
// — over the version of the file it was entered on (shared-web/writtenHere.ts, on the disk as soon as it is kept), and
// let go once a save has it. The file opened again on that version has them back. Opened on another — the person saved
// it on another device since, or someone else did — those it hasn't as they were entered go in a copy beside it, as what
// is changed in an editor does when another version comes in: they are entered over the version the file has now and
// the editor's content is taken as made over the one they were entered on, which the drive refuses to save over the
// newer, so the editor keeps it apart and opens the file again, saying so (Editor.tsx `reopen`). They are kept only
// while entering cells is all that was done since that version: after any other change (a cell cleared, a row put in,
// an undo) they would land wrong, so none are kept till a save has it. What a window only tries in the file meanwhile — a
// sheet's print settings, taken back or kept as it closes — is no such change, and is not judged as one.
import { changeWritten, readWritten } from "@leafen/shared-web/writtenHere";
import type { EngineControl } from "./engine";
import { letters, place } from "./menus/smartChips";
import type { Content } from "./wopi";

// `region`: the one `input` was typed in (a cell kept as its edit is entered), read there as it is entered again; without
// it `input` is the engine's own, canonical. A formula that doesn't parse is entered again as it was kept, showing #ERROR!
// (the engine's `invalid: "keep"`), as the editor entered it.
type Cell = { sheet: string; cell: string; input: string; region?: string };
type Kept = { over: string; cells: Cell[] };
// `enters`: the keys that enter a cell heard by when it was seen open.
type Open = { cell: string; sheet: Promise<string>; enters: number };

/** What `keepSaves` tells as it hands a save over, and once the drive has it. */
export type Along = { handed: () => number; saved: (mark: number) => void };

export type EnteredCells = Along & {
  /** Watches the engine once it has the file open, the cells kept of it here entered first. */
  watch: (control: EngineControl) => Promise<void>;
  /** Looks at once, as something is about to be tried in the file: answers once a cell finished by now is on the disk. */
  now: () => Promise<void>;
  /** What was tried is settled — taken back, or kept as a change of its own: what is done from here is judged from now. */
  settled: () => void;
  /** What was entered is in a copy now: none is kept. Answers once that is on the disk. */
  letGo: () => Promise<void>;
  stop: () => void;
};

/** Each file's cells, by its ID, under the person. */
const NAME = "leafen-office-entered-cells";
const asText = (input: unknown) => (input === null || input === undefined ? "" : String(input));
const named = (cell: Cell) => `${cell.sheet}\u0000${cell.cell}`;
const isCell = (cell: unknown): cell is Cell =>
  Boolean(cell) && ["sheet", "cell", "input"].every((field) => typeof (cell as Record<string, unknown>)[field] === "string");

/**
 * What was done since `before`, newest first, of the engine's undo list as it is `now` (newest first, and as long as
 * it keeps, which drops the oldest); null where that can't be told — an undo, or more than it keeps.
 */
export function doneSince(before: string[], now: string[]): string[] | null {
  for (let fresh = 0; fresh <= now.length; fresh++) {
    const older = now.slice(fresh);
    const whole = older.length === before.length || (now.length === before.length && fresh < now.length);
    if (whole && older.every((label, at) => label === before[at])) return now.slice(0, fresh);
  }
  return null;
}

/**
 * The cells passed over between one seen being typed in and where the keys went on to, when keys came faster than the
 * engine is looked at: of what is typed down a column, Enter by Enter, or along a row, Tab by Tab, the cells between, no
 * more than the keys that enter a cell heard meanwhile; none where the keys went elsewhere.
 */
export function passedOver(from: string, to: string | null, enters: number): string[] {
  if (!to || !/^[A-Z]+\d+$/u.test(from) || !/^[A-Z]+\d+$/u.test(to)) return [];
  const [c1, r1] = place(from), [c2, r2] = place(to);
  const between = c1 === c2 ? r2 - r1 - 1 : r1 === r2 ? c2 - c1 - 1 : -1;
  if (between < 1 || between >= enters) return [];
  return Array.from({ length: between }, (_, n) => (c1 === c2 ? `${letters(c1)}${r1 + n + 1}` : `${letters(c1 + n + 1)}${r1}`));
}

/** Lets go of the cells kept of a file the person can no longer reach: what they were is in a copy of their own (fileFate.tsx). */
export const forgetEntered = (user: string, fileId: string) => changeWritten<Kept>(NAME, user, (all) => void delete all[fileId]);

/** What was left of the file here over a version is in the drive, as a newer one: the cells entered after it are over that. */
export const enteredOver = (user: string, fileId: string, was: string, over: string) =>
  changeWritten<Kept>(NAME, user, (all) => void (all[fileId]?.over === was && (all[fileId].over = over)));

/**
 * `latest` is what the drive has of the file that the editor's content stands on, which a save that goes through changes;
 * `trying` whether something is only being tried in the file meanwhile (a sheet's print settings, printing.ts).
 */
export function keepEntered(user: string, file: () => string, latest: { current: Content | null }, trying: () => boolean): EnteredCells {
  const version = () => latest.current?.version ?? "";
  // Each with the moment it was entered: a save handed over at a moment has those before it.
  const cells = new Map<string, Cell & { at: number }>();
  let moment = 0;
  // Since when something other than entering cells was done, if it was since the version the cells are over.
  let spoiled: number | null = null;
  // The files kept under here (the file edited may become its copy), and what is kept now, written one after another
  // and each time as it is then: a cell entered while the last is written is in the next.
  const places = new Set<string>();
  let writing: Promise<void> | null = null;
  let again = false;
  const write = () => {
    if (writing) return void (again = true);
    writing = (async () => {
      do {
        again = false;
        const place = file();
        const others = [...places].filter((other) => other !== place);
        places.clear();
        const kept: Kept | null = cells.size ? { over: version(), cells: [...cells.values()].map(({ sheet, cell, input, region }) => ({ sheet, cell, input, region })) } : null;
        if (kept) places.add(place);
        // A device with no room keeps none: the cells are saved as before, once the open one is finished.
        await changeWritten<Kept>(NAME, user, (all) => {
          for (const other of others) delete all[other];
          if (kept) all[place] = kept;
          else delete all[place];
        });
      } while (again);
      writing = null;
    })();
  };
  const written = async () => {
    while (writing) await writing;
  };
  const entered = (cell: Cell) => {
    if (spoiled !== null) return;
    cells.delete(named(cell));
    cells.set(named(cell), { ...cell, at: moment });
    write();
  };
  const spoil = () => {
    spoiled = ++moment;
    cells.clear();
    write();
  };
  const stops = new AbortController();
  // Set once the engine is watched.
  let lookNow: () => Promise<void> = async () => undefined;
  let rebase: () => void = () => undefined;
  const watch = async (control: EngineControl) => {
    const labels = async () => ((await control.request("history.list", {}).catch(() => null)) as { undo?: string[] } | null)?.undo ?? null;
    const commands = (await control.request("engine.commands", {}).catch(() => null)) as { id?: string; label?: string }[] | { commands?: { id?: string; label?: string }[] } | null;
    const entering = (Array.isArray(commands) ? commands : commands?.commands ?? []).find((command) => command.id === "cell.set")?.label ?? "Enter Cell";
    await enterKept(control);
    // The undo list as last looked at: what is done since is entering cells, or the cells kept would land wrong.
    let past = await labels();
    const done = async () => {
      // What is tried is its window's steps, the person's none (the window covers the sheet): not judged, the cells
      // entered before it having been judged as it began (`now`).
      if (trying()) return;
      const now = await labels();
      if (!now) return;
      const since = past ? doneSince(past, now) : null;
      if (since === null || since.some((label) => label !== entering)) spoil();
      past = now;
    };
    const sheetNow = async () => {
      const seen = (await control.execute("document.inspect").catch(() => null)) as { activeSheet?: number; sheets?: { name?: string }[] } | null;
      return seen?.sheets?.[seen.activeSheet ?? 0]?.name ?? "";
    };
    // The cell the keys are at, where none is being typed in: the one a cell asked for with none named is.
    const activeNow = async () => ((await control.request("cell.get", {}).catch(() => null)) as { cell?: string } | null)?.cell ?? null;
    // The cell being typed in, as the engine says before it takes each key and press (it answers as it was as its next
    // frame began, before it took the keys come since), and once it has taken one that may end it: a cell finished is on
    // the disk at once, not a moment after the last key — the page may go before, as it does when it is closed right
    // after a window that saves (File › Print) ended it. Keys typed faster than a frame — a scanner's, a program's — enter
    // cells the engine is never seen typing in: down a column or along a row, those passed over are finished too.
    let open: Open | null = null;
    let line = Promise.resolve();
    // Keys that enter a cell, counted; and of each cell finished, the count as it was: what was kept as such a key was
    // pressed (`look`) gives way to what the engine has of the cell once it has taken it.
    let enterKeys = 0;
    const finishedAt = new Map<string, number>();
    const finished = async ({ cell, sheet }: Open) => {
      const where = await sheet;
      finishedAt.set(named({ sheet: where, cell, input: "" }), enterKeys);
      const now = (await control.request("cell.get", { cell, sheet: where }).catch(() => null)) as { input?: unknown } | null;
      await done();
      if (now) entered({ sheet: where, cell, input: asText(now.input) });
    };
    let later = 0;
    const look = (last: boolean, enters = false, starts = false) => {
      const before = enterKeys;
      // Where a letter that begins a cell goes, asked with what the engine shows: answered as the same frame began.
      const at = starts && !open ? activeNow() : null;
      const shown = (control.uiInspect() as Promise<{ editor?: { cell?: string } | null } | null>).then((one) => one?.editor ?? null, () => undefined);
      const seen = shown.then((editor) => (editor === undefined ? undefined : editor?.cell ?? null));
      // A key that enters the cell typed in has the cell kept on the disk as soon as the engine has taken it, the frame
      // after: the page may go the moment after, as a browser killed right after the last Enter took that cell with it.
      // Not what the cell showed as the key was pressed: the engine answers as it was before the keys of its frame, and
      // to keys faster than a frame that is the cell half typed ("=" of a formula).
      if (enters) {
        const mine = (enterKeys += 1);
        void shown.then(async (editor) => {
          if (!editor?.cell) return;
          const sheet = open?.cell === editor.cell ? await open.sheet : await sheetNow();
          const now = (await control.request("cell.get", { cell: editor.cell, sheet }).catch(() => null)) as { input?: unknown } | null;
          if (now && (finishedAt.get(named({ sheet, cell: editor.cell, input: "" })) ?? 0) < mine) entered({ sheet, cell: editor.cell, input: asText(now.input) });
        }).catch(() => undefined);
      }
      line = line.then(async () => {
        const cell = await seen;
        if (cell === undefined) return;
        if (open && open.cell !== cell) {
          const was = open;
          open = null;
          for (const passed of passedOver(was.cell, cell ?? (await activeNow()), enterKeys - was.enters)) await finished({ ...was, cell: passed });
          await finished(was);
        }
        if (cell && !open) open = { cell, sheet: sheetNow(), enters: enterKeys };
        // A letter typed in the sheet with no cell being typed in begins one, at the cell the keys are at: the engine,
        // its frame yet to come, isn't seen typing in it, and with keys faster than that never is.
        else if (cell === null && !open && at) {
          const begun = await at;
          if (begun) open = { cell: begun, sheet: sheetNow(), enters: before };
        }
        if (last) await done();
      }).catch(() => undefined);
      return line;
    };
    // A letter typed, or put together, ends no cell; any other key, or a press, may. The engine takes it at its next frame.
    const mayEnd = (event: Event) =>
      event instanceof KeyboardEvent ? event.key !== "Process" && (event.key.length > 1 || event.ctrlKey || event.metaKey) : event.type === "pointerdown";
    // Enter and Tab, and with Shift, enter the cell typed in as the engine takes them; Alt+Enter breaks its line.
    const enters = (event: Event) =>
      event instanceof KeyboardEvent && (event.key === "Enter" || event.key === "Tab") && !event.altKey && !event.ctrlKey && !event.metaKey && !event.isComposing;
    // A letter, or one put together, typed in the sheet: what begins a cell where none is being typed in.
    const begins = (event: Event) => event.target instanceof Element && event.target.matches(".office-stage canvas, .office-stage > input") &&
      (event.type === "compositionend" || (event instanceof KeyboardEvent && event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey));
    const heard = (event: Event) => {
      look(false, enters(event), begins(event));
      if (mayEnd(event)) requestAnimationFrame(() => window.setTimeout(() => look(false)));
      // Asked again a moment after the last key or press, what was done since judged.
      window.clearTimeout(later);
      later = window.setTimeout(() => look(true), 200);
    };
    for (const kind of ["keydown", "pointerdown", "compositionend"]) window.addEventListener(kind, heard, { capture: true, signal: stops.signal });
    lookNow = async () => {
      await look(true);
      await written();
    };
    rebase = () => void (line = line.then(async () => void (past = await labels())).catch(() => undefined));
  };
  // The cells kept are entered again where the file hasn't them, and kept on till a save has them: in the file opened on
  // the version they were entered on, in a copy where it opened on another (the drive has what it has of them, none
  // differing, they go).
  const enterKept = async (control: EngineControl) => {
    const kept = (await readWritten<Kept>(NAME, user))[file()];
    if (!kept || typeof kept.over !== "string" || !Array.isArray(kept.cells)) return;
    places.add(file());
    const there: Cell[] = [];
    const differ: Cell[] = [];
    for (const cell of kept.cells.filter(isCell)) {
      const now = (await control.request("cell.get", { cell: cell.cell, sheet: cell.sheet }).catch(() => null)) as { input?: unknown } | null;
      if (!now) continue;
      there.push(cell);
      if (asText(now.input) !== cell.input) differ.push(cell);
    }
    if (kept.over !== version()) {
      if (!differ.length || !latest.current) return write();
      // Not the version's, made over theirs here: the save the cells bring about is refused, and kept apart.
      latest.current = { ...latest.current, version: kept.over, changed: true };
    }
    for (const { cell, sheet, input, region } of differ) {
      await control.request("cell.set", { cell, sheet, input, invalid: "keep", ...(typeof region === "string" ? { region } : {}) }).catch(() => undefined);
    }
    for (const cell of there) entered(cell);
    if (!there.length) write();
  };
  return {
    watch,
    now: () => lookNow(),
    settled: () => rebase(),
    letGo: async () => {
      spoiled = ++moment;
      cells.clear();
      write();
      await written();
    },
    handed: () => ++moment,
    saved: (mark) => {
      for (const [name, cell] of cells) if (cell.at < mark) cells.delete(name);
      if (spoiled !== null && spoiled < mark) spoiled = null;
      write();
    },
    stop: () => stops.abort(),
  };
}
