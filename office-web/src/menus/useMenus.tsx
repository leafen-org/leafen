// The menu bar and the toolbar at work over an engine: what a line's doing
// is given to do with — the engine's commands, the clipboard, a picture from
// the computer, a small window —, and where the person is, for what they show.
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { keepCopiedCells } from "@leafen/shared-web/copiedCells";
import { readPaste } from "@leafen/shared-web/copyParts";
import { base64Of } from "../base64";
import { downloadedAs, madeToDownload } from "../download";
import { endLetter } from "../composing";
import type { Control } from "../engineCalls";
import type { EngineControl, Kind } from "../engine";
import { t, type MessageKey } from "../i18n";
import { toastFor } from "../motion";
import { asOne } from "../pageEngine";
import { PrintSettings } from "../PrintSettings";
import type { PrintedPart } from "../printing";
import { printPdf } from "../printPdf";
import { saidWhyNot, whyNot } from "../protectedSheet";
import { ScreenReader } from "../screenReader";
import { LiveWordCount } from "./LiveWordCount";
import { AskWindow } from "./AskWindow";
import { nowhere, watchHere, type Watched } from "./here";
import { keepSlidesBeside } from "./besidePage";
import { restoreView } from "./viewKept";
import { firstOfTwo, pressed } from "./keys";
import { MenuBar } from "./MenuBar";
import { foundShows } from "./foundShows";
import { MenuSearch } from "./MenuSearch";
import { rtlShown, withDirections } from "./direction";
import { useMenusFold } from "./MenusFold";
import { FindBox, finding as findIn } from "./FindBox";
import { LinkBox } from "./LinkBox";
import { NoteBox } from "./NoteBox";
import { pictureTypes, usePictureWindows } from "./pictureWindows";
import { useSlideDrawing } from "./SlideDrawing";
import { SlideRail } from "./SlideRail";
import { FindReplace } from "./FindReplace";
import { copyCells, type CopiedCells } from "./carriedCells";
import { watchCopyKeys, wordless } from "./clipboardKeys";
import { ontoClipboard } from "./ontoClipboard";
import { cellPasting, type CellPasting } from "./pasteCells";
import { regionShown } from "./wordsRead";
import { equationEnd, equationTools, useEquationBar } from "./equationBar";
import { useContextMenu } from "./context/ContextMenu";
import { useChipWindows } from "./useChipWindows";
import { useLineBoxes } from "./useLineBoxes";
import { ColumnMarks } from "./ColumnMarks";
import { useEditorOutline } from "./useEditorOutline";
import "./menubar.css";
import { followEngineLocale } from "../sheetFileLocale";
import { sheetKeys, sheetMenus, sheetTools } from "./sheets";
import { slideMenus, slideToolsAt } from "./slides";
import { StageFoot } from "./StageFoot";
import { ToolBar } from "./ToolBar";
import type { Ask, Chosen, Do, Doing, Here, Line, Menu, Page, Tool } from "./types";
import { wordMenus, wordModes, wordPreviewTools, wordTools } from "./word";

/** The names of what an engine command needs that the screens have words for (param.*). */
const worded = new Set([
  "name", "text", "path", "index", "style", "page", "x", "y", "to", "value", "color", "kind", "percent", "field", "range", "size", "char", "width",
  "height", "type", "layout", "word", "from", "count", "rows", "cols", "target", "start", "end", "level", "url", "degrees", "heading", "id", "with",
  "points", "props", "preset", "code", "pos", "anchor", "focus", "before", "after", "toX", "toY", "locale", "moves", "what", "shift", "ids", "D1",
  "instr", "action", "x0", "y0", "x1", "y1", "record", "delivery", "dx", "dy", "factor", "replaceText", "styles", "date", "window", "input", "Type",
  "angle", "format", "D", "sheet", "location", "rule", "latex", "keys", "groupBy", "columns", "unfreezes", "element", "palette", "commands", "major",
  "minor", "objective", "by", "mode", "source", "set", "changing", "sources", "rect", "colors", "smoothing", "vertical", "family", "pt", "on",
  "option", "effect", "col", "row", "at", "shape", "slides", "data", "delta", "fill", "items", "lang", "password", "variables",
]);
const menus: Record<Kind, Menu[]> = { docx: wordMenus, xlsx: sheetMenus, pptx: slideMenus };
const wordMenusRtl = withDirections(wordMenus);
/** A kind's menus, a document's with the right-to-left controls where the homes' Settings show them. */
const menusOf = (kind: Kind): Menu[] => (kind === "docx" && rtlShown() ? wordMenusRtl : menus[kind]);
/** The bar's first: the menus' search (Alt+/). */
const searchTool: Tool = { icon: "search", label: "menu.searchMenus", keys: "Alt+/", do: (doing) => doing.search() };
/** The toolbar where the person is: a presentation's changes with what is picked. */
const wordBar: Tool[] = [searchTool, ...wordTools];
/** A document's while Review suggested edits shows it as if all were accepted or rejected: a short one. */
const wordPreviewBar: Tool[] = [searchTool, ...wordPreviewTools];
const sheetBar: Tool[] = [searchTool, ...sheetTools];
const toolsAt: Record<Kind, (here: Here) => Tool[]> = {
  docx: () => wordBar,
  xlsx: () => sheetBar,
  pptx: (here) => [searchTool, ...slideToolsAt(here)],
};
/** A document's mode at the bar's end: the mark of the one it is in, its list under it. */
const modeTool = (here: Here, page: Page): Tool => here.view.readMode || page.mode?.now() === "viewing" ? { icon: "viewing", label: "mode.viewingNow", lines: wordModes }
  : here.view.trackChanges ? { icon: "suggesting", label: "mode.suggestingNow", lines: wordModes } : { icon: "editing", label: "mode.editingNow", lines: wordModes };

/** The lines whose keys the page answers (Line.own), in the menus and the lists under them, and the toolbar's buttons that are. */
function ownLines(menus: Menu[], tools: Tool[]): { keys: string; do: Do; when?: (here: Here) => boolean }[] {
  const owned: ReturnType<typeof ownLines> = [];
  const walk = (lines: Line[]) => {
    for (const line of lines) {
      if (line === "line") continue;
      if (line.own && line.keys && line.do) owned.push({ keys: line.keys, do: line.do, when: line.ownWhen });
      if (line.own && line.alsoKeys && line.do) owned.push({ keys: line.alsoKeys, do: line.do, when: line.ownWhen });
      if (Array.isArray(line.sub)) walk(line.sub);
    }
  };
  for (const menu of menus) walk(menu.lines);
  for (const tool of tools) if (tool !== "line" && "own" in tool && tool.own && tool.keys) owned.push({ keys: tool.keys, do: tool.do });
  return owned;
}

export function useMenus({ control, kind, page: filePage, stem, download, pdf, made, ran, hold, bytes, onPanel, waiting = false }: {
  /** The engine, once it has the file open to be changed. */
  control: EngineControl | null;
  /** The editor still comes, the file drawn to read meanwhile: the bar and the toolbar stand where they will, off. */
  waiting?: boolean;
  kind: Kind | null;
  page: Page;
  /** The file's whole name, which files kept from it are named after (download.ts). */
  stem: string;
  download: (bytes: Uint8Array, name: string) => void;
  /** The file as a PDF, of a workbook the sheet shown alone or all of them. */
  pdf: (what: PrintedPart) => Promise<Uint8Array>;
  /** Another file the engine makes of it, handed over under `path` (engine.ts). */
  made: (path: string, command: string, params?: object) => Promise<Uint8Array>;
  /** After a command: another font may be in use, or the file saved in another format. */
  ran: () => void;
  /** Keeps the editor from saving by itself while what is in the file is only being tried, what is unsaved before it taken first; given what takes it back, null once it is settled. */
  hold: (takeBack: (() => Promise<void>) | null) => Promise<void>;
  /** The file as last saved, or as it opened. */
  bytes: () => Uint8Array | null;
  /** One of the menus' own side sheets is being opened: what else stands beside the file makes room for it. */
  onPanel?: () => void;
}): { bar: ReactNode; tools: ReactNode; over: ReactNode; panel: ReactNode } {
  const [here, setHere] = useState(nowhere);
  const hereNow = useRef(here);
  hereNow.current = here;
  const [ask, setAsk] = useState<Ask | null>(null);
  const [searching, setSearching] = useState(false);
  const [finding, setFinding] = useState(false);
  const [linking, setLinking] = useState<string | null>(null);
  const [noting, setNoting] = useState<{ x: number; y: number } | null>(null);
  // Where the file was last pressed: the cell chosen, whose note box opens beside it (NoteBox.tsx).
  const pressedAt = useRef<{ x: number; y: number } | null>(null);
  useEffect(() => {
    const press = (event: PointerEvent) => {
      if (event.target instanceof HTMLCanvasElement) pressedAt.current = { x: event.clientX, y: event.clientY };
    };
    document.addEventListener("pointerdown", press, true);
    return () => document.removeEventListener("pointerdown", press, true);
  }, []);
  const [replacing, setReplacing] = useState<string | null>(null);
  // A sheet's Print settings (PrintSettings.tsx), what is chosen in them in the file till they are closed: to print, or,
  // as File › Download › PDF opens them, to keep as a PDF.
  const [printing, setPrinting] = useState<"print" | "keep" | null>(null);
  const equationBar = useEquationBar();
  // A line's words, or the words a window's work failed with.
  const [told, setTold] = useState<MessageKey | { words: string; undo?: () => void; done?: true } | null>(null);
  const pictures = usePictureWindows(() => setTold("menu.notHere"));
  const { drivePicture, cameraPicture, urlPicture, driveFile } = pictures;
  const { draw, sheet: drawingSheet } = useSlideDrawing(kind === "pptx" ? control : null);
  // Whether the sheet shown takes what a window is to be opened for, told where it doesn't before anything is written in it.
  const takes = useCallback(async (command: string) => Boolean(await control?.takes(command)) || (setTold("menu.protectedSheet"), false), [control]);
  const { emoji, split, boxes } = useLineBoxes({ kind, control, takes, tell: setTold, again: useCallback(() => again.current(), []) });
  const again = useRef<() => void>(() => undefined);
  const watching = useRef<Watched | null>(null);
  // A document's outline sidebar beside the page (useEditorOutline.tsx), which View's line folds and unfolds.
  const editorOutline = useEditorOutline({ control, kind, here, again: useCallback(() => again.current(), []) });
  const page = useMemo(() => (editorOutline.outline ? { ...filePage, outline: editorOutline.outline } : filePage), [filePage, editorOutline.outline]);
  // What had the keys before a window of ours opened over the page.
  const before = useRef<HTMLElement | null>(null);
  useEffect(() => {
    if (!control || !kind) return;
    const watched = watchHere(control, kind, setHere);
    again.current = watched.again;
    watching.current = watched;
    // What the person keeps of the View, put back in the file just opened.
    const restored = restoreView(kind, control).then(() => watched.again(), () => undefined);
    const letSlides = kind === "pptx" ? keepSlidesBeside(control, restored, watched.again) : () => undefined;
    return () => (letSlides(), watched.stop());
  }, [control, kind]);
  const chipWindows = useChipWindows({ control, kind, here, bytes, onPanel, again: useCallback(() => again.current(), []),
    ask: useCallback((wanted: Ask) => ((before.current = document.activeElement as HTMLElement | null), setAsk(wanted)), []) });
  // Read only while previewed so: the page's keys change nothing in it, but finding in it and printing it.
  const asIf = chipWindows.asIf;
  const asIfNow = useRef(asIf);
  asIfNow.current = asIf;
  useEffect(() => {
    if (!told) return;
    const timer = window.setTimeout(() => setTold(null), toastFor);
    return () => window.clearTimeout(timer);
  }, [told]);
  // A workbook's own ways to paste (pasteCells.ts), told of what is copied.
  const cells = useRef<CellPasting | null>(null);
  // What a line does it does by an engine of its own (pageEngine.ts): all of it is one undo, however many commands it takes.
  const lineDoing = useMemo(() => {
    if (!control || !kind) return null;
    return (engine: Control): Doing => {
      const run = async (command: string, params: object = {}) => {
        // A file's path ("*.pdf", named for the file); a paragraph's path, a list of numbers, goes as it is.
        const given = (params as { path?: unknown }).path;
        const path = typeof given === "string" ? given : undefined;
        // With nothing chosen on a slide, its engine would take away the slide itself.
        if (kind === "pptx" && command === "edit.delete" && !("ids" in params) && (await watching.current?.now())?.nothing !== false) return undefined;
        try {
          if (command === "edit.undo" || command === "edit.redo") {
            const stepped = await control.step(command === "edit.undo" ? "undo" : "redo");
            if (kind === "xlsx") await followEngineLocale();
            return stepped;
          }
          return await engine.execute(command, path?.startsWith("*") ? { ...params, path: `${stem}${path.slice(1)}` } : params);
        } catch (error) {
          setTold(whyNot(error));
          return undefined;
        } finally {
          again.current();
          if (path || /font/iu.test(command)) ran();
        }
      };
      return {
        run,
        page,
        here: () => hereNow.current,
        tell: (words, undo) => setTold({ words, undo, done: true }),
        ask: async (wanted) => {
          before.current = document.activeElement as HTMLElement | null;
          if (!wanted.runs || (await takes(wanted.runs))) setAsk(wanted);
        },
        note: async () => {
          before.current = document.activeElement as HTMLElement | null;
          if (!(await takes("review.newNote"))) return;
          const canvas = document.querySelector(".office-stage canvas")?.getBoundingClientRect();
          const pressed = pressedAt.current;
          // Beside the cell pressed (its right edge is a little past the press), else at the sheet's top left.
          setNoting(pressed ? { x: pressed.x + 36, y: pressed.y - 10 } : { x: (canvas?.left ?? 0) + 160, y: (canvas?.top ?? 0) + 160 });
        },
        emoji: () => emoji(run),
        split,
        link: async () => {
          before.current = document.activeElement as HTMLElement | null;
          if (!(await takes("insert.link"))) return;
          // What is chosen stays the link's words; with nothing chosen the link brings its own.
          const chosen = kind === "docx" ? ((await control.execute("document.selection").catch(() => null)) as { anchor?: unknown; focus?: unknown } | null) : null;
          setLinking(chosen && JSON.stringify(chosen.anchor) !== JSON.stringify(chosen.focus) ? "chosen" : "");
        },
        findReplace: (text = "") => {
          before.current = document.activeElement as HTMLElement | null;
          setFinding(false);
          setReplacing(text);
        },
        made: (path, command, params) => made(path, command, params).catch(() => (setTold("menu.notHere"), null)),
        give: (bytes, ending) => download(bytes, downloadedAs(stem, ending)),
        stem,
        bytes,
        keep: async (command, params, ending) => {
          const made = await madeToDownload(run, stem, command, params, ending);
          if (made) download(made[1], made[0]);
        },
        asPdf: (way) => {
          if (kind === "xlsx") {
            before.current = document.activeElement as HTMLElement | null;
            return setPrinting(way);
          }
          endLetter().then(() => pdf(way === "print" ? "active" : "all"))
            .then((made) => (way === "print" ? printPdf(made) : download(made, downloadedAs(stem, "pdf"))), () => setTold("menu.notHere"));
        },
        drivePicture,
        driveFile,
        cameraPicture,
        urlPicture,
        draw: (drawn) => draw(drawn, run),
        chips: chipWindows.chips ? { ...chipWindows.chips, engine: engine.execute } : undefined,
        picture: async (then) => {
          if (!(await takes("insert.picture"))) return;
          const input = document.createElement("input");
          input.type = "file";
          input.accept = pictureTypes.join(",");
          input.onchange = async () => {
            const file = input.files?.[0];
            if (file) void then({ name: file.name, mime: file.type, base64: await base64Of(file) });
          };
          input.click();
        },
        // What is chosen goes to the clipboard first, and a cut takes it out of the file only once it is there; where
        // the browser won't take it the person is told to use the keys, and nothing is taken out.
        copied: async (cut) => {
          const where = kind === "xlsx" ? regionShown(engine).then(({ region }) => (region ? { region } : {})) : Promise.resolve({});
          // What a cell holds beyond the words that show, and the cells themselves, go to other workbooks opened here, and not to the clipboard.
          const user = loadSession()?.user.id ?? "";
          const keep = (made: CopiedCells) => made.text && (cells.current?.copied(made), keepCopiedCells(made.record, user));
          // What is chosen now, not as it was before the last key or press.
          const chosen = kind === "xlsx" ? Promise.resolve(null) : (watching.current?.now() ?? Promise.resolve(null));
          const none = (now: Chosen | null) => (kind === "pptx" ? now?.nothing !== false : now?.nothing);
          const copying = kind !== "xlsx" ? chosen.then((now) => (none(now) ? {} : run("edit.copy"))).then((made) => (made ?? {}) as CopiedCells)
            : where.then((shown) => copyCells(control.under, { html: true, record: true, ...shown }, user, keep))
              .catch((error: unknown): CopiedCells => (setTold(whyNot(error)), {})).finally(() => again.current());
          const object = chosen.then((now) => (kind === "pptx" ? !none(now) : Boolean(now?.object)));
          const done = await ontoClipboard(copying, object, cut ? async () => run("edit.cut", await where) : undefined);
          if (done === "refused") setTold(cut ? "menu.cutByKeys" : "menu.copyByKeys");
        },
        search: () => {
          before.current = document.activeElement as HTMLElement | null;
          setSearching(true);
        },
        paste: async (plain) => {
          const held = await readPaste();
          if (!held) return setTold("menu.pasteByKeys");
          // A picture goes in as the keys' paste puts one in, which tells one from the words it may come with (the Office Editor's pasting.js).
          if (!plain && held.files.length) {
            const stage = document.querySelector(".office-stage canvas");
            return void stage?.dispatchEvent(new ClipboardEvent("paste", { clipboardData: held, bubbles: true, cancelable: true }));
          }
          const html = held.getData("text/html") || undefined;
          const words = held.getData("text/plain") || undefined;
          if (cells.current) return void cells.current.paste(held);
          // Nothing the computer's clipboard can hold: what the engine itself copied, a shape or a slide.
          const text = words === wordless ? undefined : words;
          if (plain) await run("edit.pasteText", text ? { text } : {});
          else await run("edit.paste", { ...(text ? { text } : {}), ...(html ? { html } : {}) });
        },
        pasteSpecial: kind === "xlsx" ? (special) => cells.current?.special(special) : undefined,
      };
    };
  }, [control, kind, page, stem, bytes, download, pdf, made, ran, drivePicture, driveFile, cameraPicture, urlPicture, draw, chipWindows.chips, takes, emoji, split]);
  const doing = useMemo(() => (control && lineDoing ? lineDoing(control) : null), [control, lineDoing]);
  const act = useCallback((what: Do) => void (control && lineDoing && what(lineDoing(asOne(control)))), [control, lineDoing]);
  useEffect(() => {
    if (!control || !doing || kind !== "xlsx") return;
    const pasting = cellPasting({ control, run: doing.run, region: () => regionShown(control), tell: setTold });
    cells.current = pasting;
    const stop = pasting.watch(() => hereNow.current);
    return () => (stop(), (cells.current = null), undefined);
  }, [control, doing, kind]);
  useEffect(() => doing && kind ? watchCopyKeys(kind, () => watching.current?.chosen() ?? null, (cut) => doing.copied(cut)) : undefined, [doing, kind]);
  // The page's own keys, over the engine's: its own ⌘P opens a page of its whole menu, and on a Mac ⌥/ types ÷.
  useEffect(() => {
    if (!doing || !kind || !control) return;
    const owned: ReturnType<typeof ownLines> = [...ownLines(menusOf(kind), toolsAt[kind](nowhere)), ...(kind === "xlsx" ? sheetKeys : [])];
    const press = (event: KeyboardEvent) => {
      if (asIfNow.current && !pressed("Mod+F", event) && !pressed("Mod+P", event)) return;
      // Undo and redo as the page has them, over the file itself, once something the page did as one is there to undo;
      // and a presentation's ⌘⇧Z, which its engine doesn't know. In a box of the engine's they are the box's.
      const way = pressed("Mod+Z", event) ? "undo" : pressed("Mod+Y", event) || pressed("Mod+Shift+Z", event) ? "redo" : null;
      const pages = kind === "pptx" ? pressed("Mod+Shift+Z", event) : control.holds();
      if (way && pages && !hereNow.current.boxed && event.target instanceof Element && event.target.closest(".office-stage")) {
        event.preventDefault();
        event.stopImmediatePropagation();
        return void endLetter().then(() => doing.run(`edit.${way}`));
      }
      // ⌘K opens the page's link box (LinkBox.tsx), not the engine's own window.
      if (pressed("Mod+K", event) && !event.shiftKey && !event.altKey) {
        event.preventDefault();
        event.stopImmediatePropagation();
        return void doing.link();
      }
      // ⌘F opens the page's find box (FindBox.tsx), not the engine's own pane.
      if (pressed("Mod+F", event) && !event.shiftKey && !event.altKey) {
        event.preventDefault();
        event.stopImmediatePropagation();
        before.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        return setFinding(true);
      }
      const line = owned.find((line) => pressed(line.keys, event) && (!line.when || line.when(hereNow.current)));
      if (!line) return void (owned.some((one) => firstOfTwo(one.keys, event)) && (event.preventDefault(), event.stopImmediatePropagation()));
      event.preventDefault();
      event.stopImmediatePropagation();
      // A letter being put together is the document's first, as the window opened takes the keys.
      void endLetter().then(() => act(line.do));
    };
    window.addEventListener("keydown", press, true);
    return () => window.removeEventListener("keydown", press, true);
  }, [doing, kind, control, act]);
  const context = useContextMenu({ control, kind, here, page, onDo: act, again: useCallback(() => again.current(), []) });
  const picked = here.picked;
  // A presentation's toolbar is another while its theme builder is open, with the theme itself or a layout chosen (slides.ts).
  const master = here.view.master === true;
  const theme = master && (here.view.built as { layout?: unknown } | undefined)?.layout === null;
  const shownTools = useMemo(
    () => (kind ? toolsAt[kind]({ ...nowhere, picked, view: master ? { master, built: { layout: theme ? null : "" } } : {} }) : null), [kind, picked, master, theme]);
  // A command found by its name that has no line of the menus: run as it is where it needs nothing, else what it needs
  // is asked for first, by its own names of it. It is never tried without: an engine may take it so and do it with
  // values of its own, changing the file with what the person never chose.
  const runFound = useCallback((command: string, needs: string[], name: string) => {
    if (!control) return;
    // A number, true or false as such; a list or a set of settings written as JSON as what it says.
    const json = (value: string): unknown => {
      try {
        return JSON.parse(value);
      } catch {
        return value;
      }
    };
    const asIs = (value: string): unknown =>
      /^-?\d+(\.\d+)?$/u.test(value) ? Number(value) : value === "true" ? true : value === "false" ? false : /^[[{]/u.test(value) ? json(value) : value;
    const shows = foundShows[command];
    if (shows && doing) return act(shows);
    if (!needs.length) return void control.execute(command, {}).then(() => again.current(), (error) => setTold(whyNot(error)));
    before.current = document.activeElement as HTMLElement | null;
    doing?.ask({
      runs: command,
      title: "menu.searchMenus",
      told: [["search.command", name]],
      // Each in the screen's words where it has them, else as the engine calls it.
      fields: needs.map((name) => (worded.has(name) ? { name, label: `param.${name}` as MessageKey } : { name, label: "search.value", text: name })),
      then: (values) => control.execute(command, Object.fromEntries(Object.entries(values).map(([name, value]) => [name, asIs(value)])))
        .then(() => again.current(), (error) => setTold(whyNot(error))),
    });
  }, [control, doing, act]);
  // The box searches again only as what is sought changes, not as the page draws anew.
  const fold = useMenusFold(kind, Boolean(doing));
  const findInFile = useCallback((text: string) => (control && kind ? findIn(kind, control, text) : Promise.resolve({ count: 0, first: -1, go: async () => undefined })), [control, kind]);
  if (!kind || (!doing && !waiting)) return { bar: null, tools: null, over: null, panel: null };
  const bar = <MenuBar menus={menusOf(kind)} here={here} page={page} onDo={act} />;
  const toolBar = asIf ? <ToolBar tools={wordPreviewBar} after={fold} here={here} page={page} onDo={act} />
    : <ToolBar tools={shownTools ?? []} end={kind === "docx" ? modeTool(here, page) : undefined} after={fold} here={here} page={page} onDo={act} />;
  // While the editor comes: where they will be, off, so the frame stands round a file from the first.
  const rail = kind === "pptx" && <SlideRail onDo={act} />;
  if (!doing) return { bar: <div className="bars-off" inert>{bar}</div>, tools: <div className="bars-off" inert>{toolBar}{rail}</div>, over: null, panel: null };
  return {
    bar,
    tools: (
      <>
        {toolBar}
        {rail}
        {kind === "docx" && equationBar && <ToolBar tools={equationTools} end={equationEnd} here={here} page={page} onDo={act} />}
        <StageFoot kind={kind} here={here} page={page} onDo={act} />
      </>
    ),
    over: (
      <>
        {context}
        {editorOutline.node}
        {control && <ScreenReader control={control} kind={kind} />}
        {control && kind === "docx" && <ColumnMarks control={control} here={here} bytes={bytes} />}
        {control && kind === "docx" && <LiveWordCount control={control} here={here} page={page} onDo={act} />}
        {searching && (
          <MenuSearch kind={kind} menus={menusOf(kind)} here={here} page={page} korean={/^ko\b/iu.test(document.documentElement.lang)} onDo={act} onRun={runFound}
            onClose={() => (setSearching(false), window.setTimeout(() => before.current?.focus({ preventScroll: true })))} />
        )}
        {noting && control && (
          <NoteBox control={control} at={noting} onNotHere={() => setTold("menu.notHere")} onClose={() => (setNoting(null), window.setTimeout(() => before.current?.focus({ preventScroll: true })))} />
        )}
        {linking !== null && control && kind && (
          <LinkBox kind={kind} control={control} selected={linking} onClose={() => (setLinking(null), window.setTimeout(() => before.current?.focus({ preventScroll: true })))} />
        )}
        {finding && control && (
          <FindBox kind={kind} find={findInFile} onClose={() => (setFinding(false), window.setTimeout(() => before.current?.focus({ preventScroll: true })))}
            onMore={(text) => doing.findReplace(text)} />
        )}
        {boxes}
        {pictures.windows}
        {drawingSheet}
        {chipWindows.over}
        {printing && control && (
          <PrintSettings control={control} pdf={pdf} hold={hold} keeping={printing === "keep"} onPrint={printing === "keep" ? (made) => download(made, downloadedAs(stem, "pdf")) : printPdf}
            onClose={() => (setPrinting(null), again.current(), window.setTimeout(() => before.current?.focus({ preventScroll: true })))} />
        )}
        {replacing !== null && control && (
          <FindReplace kind={kind} control={control} initial={replacing}
            onClose={() => (setReplacing(null), window.setTimeout(() => before.current?.focus({ preventScroll: true })))} />
        )}
        {ask && <AskWindow key={ask.title} ask={ask} onClose={() => (setAsk(null), window.setTimeout(() => before.current?.focus({ preventScroll: true })))}
          onFailed={(error) => setTold({ words: saidWhyNot(error) })} />}
        {told && (
          <div className={`toast${typeof told === "object" && told.done ? " mode-toast" : ""}`} role="status">
            {typeof told === "string" ? t(told) : told.words}
            {typeof told === "object" && told.undo && <button type="button" onClick={() => (setTold(null), told.undo?.())}>{t("menu.undo")}</button>}
          </div>
        )}
      </>
    ),
    panel: chipWindows.panel,
  };
}
