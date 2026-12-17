// The menu bar and the toolbar at work over an engine: what a line's doing
// is given to do with — the engine's commands, the clipboard, a picture from
// the computer, a small window —, and where the person is, for what they show.
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { copyParts, readParts } from "@leafen/shared-web/copyParts";
import { base64Of } from "../base64";
import { endLetter } from "../composing";
import type { Kind } from "../engine";
import { t, type MessageKey } from "../i18n";
import { toastFor } from "../motion";
import { PrintSettings } from "../PrintSettings";
import type { PrintedPart } from "../printing";
import { printPdf } from "../printPdf";
import { ScreenReader } from "../screenReader";
import { LiveWordCount } from "./LiveWordCount";
import { AskWindow } from "./AskWindow";
import { nowhere, watchHere } from "./here";
import { restoreView } from "./viewKept";
import { pressed } from "./keys";
import { MenuBar } from "./MenuBar";
import { MenuSearch } from "./MenuSearch";
import { rtlShown, withDirections } from "./direction";
import { useMenusFold } from "./MenusFold";
import { FindBox, finding as findIn } from "./FindBox";
import { LinkBox } from "./LinkBox";
import { NoteBox } from "./NoteBox";
import { pictureTypes, usePictureWindows } from "./pictureWindows";
import { useSlideDrawing } from "./SlideDrawing";
import { FindReplace } from "./FindReplace";
import { tableOf, watchCopyKeys, wordless } from "./clipboardKeys";
import { equationEnd, equationTools, useEquationBar } from "./equationBar";
import { useContextMenu } from "./context/ContextMenu";
import { useChipWindows } from "./useChipWindows";
import { useEditorOutline } from "./useEditorOutline";
import type { Control } from "./context/place";
import "./menubar.css";
import { sheetMenus, sheetTools } from "./sheets";
import { slideMenus, slideToolsAt } from "./slides";
import { StageFoot } from "./StageFoot";
import { ToolBar } from "./ToolBar";
import type { Ask, Do, Doing, Here, Line, Menu, Page, Tool } from "./types";
import { wordMenus, wordModes, wordTools } from "./word";

type Copied = { text?: string; html?: string };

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
/** The bar's first, as the original's: the menus' search (Alt+/). */
const searchTool: Tool = { icon: "search", label: "menu.searchMenus", keys: "Alt+/", do: (doing) => doing.search() };
/** The toolbar where the person is: a presentation's changes with what is picked, as the original's. */
const wordBar: Tool[] = [searchTool, ...wordTools];
const sheetBar: Tool[] = [searchTool, ...sheetTools];
const toolsAt: Record<Kind, (here: Here) => Tool[]> = {
  docx: () => wordBar,
  xlsx: () => sheetBar,
  pptx: (here) => [searchTool, ...slideToolsAt(here)],
};
/** A document's mode at the bar's end, as the original's: the mark of the one it is in, its list under it. */
const modeTool = (here: Here): Tool => here.view.readMode ? { icon: "viewing", label: "mode.viewingNow", lines: wordModes }
  : here.view.trackChanges ? { icon: "suggesting", label: "mode.suggestingNow", lines: wordModes } : { icon: "editing", label: "mode.editingNow", lines: wordModes };

/** The lines whose keys the page answers (Line.own), in the menus and the lists under them, and the toolbar's buttons that are. */
function ownLines(menus: Menu[], tools: Tool[]): { keys: string; do: Do }[] {
  const owned: { keys: string; do: Do }[] = [];
  const walk = (lines: Line[]) => {
    for (const line of lines) {
      if (line === "line") continue;
      if (line.own && line.keys && line.do) owned.push({ keys: line.keys, do: line.do });
      if (line.own && line.alsoKeys && line.do) owned.push({ keys: line.alsoKeys, do: line.do });
      if (Array.isArray(line.sub)) walk(line.sub);
    }
  };
  for (const menu of menus) walk(menu.lines);
  for (const tool of tools) if (tool !== "line" && "own" in tool && tool.own && tool.keys) owned.push({ keys: tool.keys, do: tool.do });
  return owned;
}

/** What is on the computer's clipboard, as text and as rich text; null where the browser doesn't let it be read. */
async function clipboard(): Promise<Copied | null> {
  const read = await readParts(["text/plain", "text/html"]);
  return read && { text: read["text/plain"], html: read["text/html"] };
}

/**
 * Puts what the engine copies on the computer's clipboard, every app's one way — begun with the press, before the
 * engine has answered, as a browser asks —: "put", "refused" by the browser, or "nothing" to copy. An `object`
 * without words is put as the mark its engine's own copy is known by.
 */
async function toClipboard(copying: Promise<Copied>, object: boolean): Promise<"put" | "refused" | "nothing"> {
  const words = copying.then(({ text }) => text || (object ? wordless : Promise.reject(new Error("nothing"))));
  const rich = copying.then(({ text, html }) => html || (text ? tableOf(text) : ""));
  const put = await copyParts({ "text/plain": words, "text/html": rich });
  return put ? "put" : (await words.catch(() => "")) ? "refused" : "nothing";
}

export function useMenus({ control, kind, page: filePage, stem, download, pdf, made, ran, hold, waiting = false }: {
  /** The engine, once it has the file open to be changed. */
  control: Control | null;
  /** The editor still comes, the file drawn to read meanwhile: the bar and the toolbar stand where they will, off. */
  waiting?: boolean;
  kind: Kind | null;
  page: Page;
  /** The file's name without its ending, which files kept from it take. */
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
  // as the original's File › Download › PDF opens them, to keep as a PDF.
  const [printing, setPrinting] = useState<"print" | "keep" | null>(null);
  const equationBar = useEquationBar();
  const [told, setTold] = useState<MessageKey | null>(null);
  const pictures = usePictureWindows(() => setTold("menu.notHere"));
  const { drivePicture, cameraPicture, urlPicture, driveFile } = pictures;
  const { draw, sheet: drawingSheet } = useSlideDrawing(kind === "pptx" ? control : null);
  const again = useRef<() => void>(() => undefined);
  // A document's outline sidebar beside the page (useEditorOutline.tsx), which View's line folds and unfolds.
  const editorOutline = useEditorOutline({ control, kind, here, again: useCallback(() => again.current(), []) });
  const page = useMemo(() => (editorOutline.outline ? { ...filePage, outline: editorOutline.outline } : filePage), [filePage, editorOutline.outline]);
  // What had the keys before a window of ours opened over the page.
  const before = useRef<HTMLElement | null>(null);
  useEffect(() => {
    if (!control || !kind) return;
    const watched = watchHere(control, kind, setHere);
    again.current = watched.again;
    // What the person keeps of the View, put back in the file just opened.
    void restoreView(kind, control).then(() => watched.again(), () => undefined);
    return watched.stop;
  }, [control, kind]);
  const chipWindows = useChipWindows({ control, kind, here, again: useCallback(() => again.current(), []),
    ask: useCallback((wanted: Ask) => ((before.current = document.activeElement as HTMLElement | null), setAsk(wanted)), []) });
  useEffect(() => {
    if (!told) return;
    const timer = window.setTimeout(() => setTold(null), toastFor);
    return () => window.clearTimeout(timer);
  }, [told]);
  const doing = useMemo((): Doing | null => {
    if (!control || !kind) return null;
    const run = async (command: string, params: object = {}) => {
      // A file's path ("*.pdf", named for the file); a paragraph's path, a list of numbers, goes as it is.
      const given = (params as { path?: unknown }).path;
      const path = typeof given === "string" ? given : undefined;
      try {
        return await control.execute(command, path?.startsWith("*") ? { ...params, path: `${stem}${path.slice(1)}` } : params);
      } catch {
        setTold("menu.notHere");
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
      ask: (wanted) => {
        before.current = document.activeElement as HTMLElement | null;
        setAsk(wanted);
      },
      note: () => {
        before.current = document.activeElement as HTMLElement | null;
        const canvas = document.querySelector(".office-stage canvas")?.getBoundingClientRect();
        const pressed = pressedAt.current;
        // Beside the cell pressed (its right edge is a little past the press), else at the sheet's top left.
        setNoting(pressed ? { x: pressed.x + 36, y: pressed.y - 10 } : { x: (canvas?.left ?? 0) + 160, y: (canvas?.top ?? 0) + 160 });
      },
      link: async () => {
        before.current = document.activeElement as HTMLElement | null;
        // What is chosen stays the link's words; with nothing chosen the link brings its own.
        const chosen = kind === "docx" ? ((await control?.execute("document.selection").catch(() => null)) as { anchor?: unknown; focus?: unknown } | null) : null;
        setLinking(chosen && JSON.stringify(chosen.anchor) !== JSON.stringify(chosen.focus) ? "chosen" : "");
      },
      findReplace: (text = "") => {
        before.current = document.activeElement as HTMLElement | null;
        setFinding(false);
        setReplacing(text);
      },
      made: (path, command, params) => made(path, command, params).catch(() => (setTold("menu.notHere"), null)),
      give: (bytes, ending) => download(bytes, `${stem}.${ending}`),
      stem,
      keep: async (command, params, ending) => {
        const made = (await run(command, params)) as { base64?: string; data?: string; png?: string } | undefined;
        const bytes = made?.base64 ?? made?.data ?? made?.png;
        if (bytes) download(Uint8Array.from(atob(bytes), (letter) => letter.charCodeAt(0)), `${stem}.${ending}`);
      },
      asPdf: (way) => {
        if (kind === "xlsx") {
          before.current = document.activeElement as HTMLElement | null;
          return setPrinting(way);
        }
        endLetter().then(() => pdf(way === "print" ? "active" : "all"))
          .then((made) => (way === "print" ? printPdf(made) : download(made, `${stem}.pdf`)), () => setTold("menu.notHere"));
      },
      drivePicture,
      driveFile,
      cameraPicture,
      urlPicture,
      draw,
      chips: chipWindows.chips ?? undefined,
      picture: (then) => {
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
      // the browser won't take it the person is told to use the keys, and nothing is taken out (as the original).
      copied: async (cut) => {
        const copying = run("edit.copy", kind === "xlsx" ? { html: true } : {}).then((made) => (made ?? {}) as Copied);
        const object = kind === "pptx" || Boolean(hereNow.current.object);
        const done = await toClipboard(copying, object);
        if (done === "refused") return setTold(cut ? "menu.cutByKeys" : "menu.copyByKeys");
        if (!cut || done === "nothing") return;
        await run("edit.cut");
        // Cutting, the engine put its plain words there over them.
        await toClipboard(copying, object);
      },
      search: () => {
        before.current = document.activeElement as HTMLElement | null;
        setSearching(true);
      },
      paste: async (plain) => {
        const held = await clipboard();
        if (!held) return setTold("menu.pasteByKeys");
        const { html } = held;
        const text = held.text === wordless ? undefined : held.text;
        // Nothing the computer's clipboard can hold: what the engine itself copied, a shape or a slide.
        if (plain && kind === "xlsx") await run("edit.paste", { text: text ?? "" });
        else if (plain) await run("edit.pasteText", text ? { text } : {});
        else await run("edit.paste", { ...(text ? { text } : {}), ...(html ? { html } : {}) });
      },
    };
  }, [control, kind, page, stem, download, pdf, made, ran, drivePicture, driveFile, cameraPicture, urlPicture, draw, chipWindows.chips]);
  useEffect(() => doing && kind ? watchCopyKeys(kind, () => hereNow.current, (cut) => doing.copied(cut)) : undefined, [doing, kind]);
  // The page's own keys, over the engine's: its own ⌘P opens a page of its whole menu, and on a Mac ⌥/ types ÷.
  useEffect(() => {
    if (!doing || !kind) return;
    const owned = ownLines(menusOf(kind), toolsAt[kind](nowhere));
    const press = (event: KeyboardEvent) => {
      // ⌘K opens the page's link box (LinkBox.tsx), as the original's, not the engine's own window.
      if (pressed("Mod+K", event) && !event.shiftKey && !event.altKey) {
        event.preventDefault();
        event.stopImmediatePropagation();
        return void doing.link();
      }
      // ⌘F opens the page's find box (FindBox.tsx), as the original's, not the engine's own pane.
      if (pressed("Mod+F", event) && !event.shiftKey && !event.altKey) {
        event.preventDefault();
        event.stopImmediatePropagation();
        before.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        return setFinding(true);
      }
      const line = owned.find((line) => pressed(line.keys, event));
      if (!line) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      // A letter being put together is the document's first, as the window opened takes the keys.
      void endLetter().then(() => line.do(doing));
    };
    window.addEventListener("keydown", press, true);
    return () => window.removeEventListener("keydown", press, true);
  }, [doing, kind]);
  const act = useCallback((what: Do) => void (doing && what(doing)), [doing]);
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
    if (!needs.length) return void control.execute(command, {}).then(() => again.current(), () => setTold("menu.notHere"));
    before.current = document.activeElement as HTMLElement | null;
    setAsk({
      title: "menu.searchMenus",
      told: [["search.command", name]],
      // Each in the screen's words where it has them, else as the engine calls it.
      fields: needs.map((name) => (worded.has(name) ? { name, label: `param.${name}` as MessageKey } : { name, label: "search.value", text: name })),
      then: (values) => control.execute(command, Object.fromEntries(Object.entries(values).map(([name, value]) => [name, asIs(value)])))
        .then(() => again.current(), () => setTold("menu.notHere")),
    });
  }, [control]);
  // The box searches again only as what is sought changes, not as the page draws anew.
  const fold = useMenusFold(kind, Boolean(doing));
  const findInFile = useCallback((text: string) => (control && kind ? findIn(kind, control, text) : Promise.resolve({ count: 0, first: -1, go: async () => undefined })), [control, kind]);
  if (!kind || (!doing && !waiting)) return { bar: null, tools: null, over: null, panel: null };
  const bar = <MenuBar menus={menusOf(kind)} here={here} page={page} onDo={act} />;
  const toolBar = <ToolBar tools={shownTools ?? []} end={kind === "docx" ? modeTool(here) : undefined} after={fold} moreKept={kind === "docx"} here={here} page={page} onDo={act} />;
  // While the editor comes: where they will be, off, as the original's frame stands round a file from the first.
  if (!doing) return { bar: <div className="bars-off" inert>{bar}</div>, tools: <div className="bars-off" inert>{toolBar}</div>, over: null, panel: null };
  return {
    bar,
    tools: (
      <>
        {toolBar}
        {kind === "docx" && equationBar && <ToolBar tools={equationTools} end={equationEnd} here={here} page={page} onDo={act} />}
        <StageFoot kind={kind} here={here} page={page} onDo={act} />
      </>
    ),
    over: (
      <>
        {context}
        {editorOutline.node}
        {control && <ScreenReader control={control} kind={kind} />}
        {control && kind === "docx" && <LiveWordCount control={control} />}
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
        {pictures.windows}
        {drawingSheet}
        {chipWindows.over}
        {printing && control && (
          <PrintSettings control={control} pdf={pdf} hold={hold} keeping={printing === "keep"} onPrint={printing === "keep" ? (made) => download(made, `${stem}.pdf`) : printPdf}
            onClose={() => (setPrinting(null), again.current(), window.setTimeout(() => before.current?.focus({ preventScroll: true })))} />
        )}
        {replacing !== null && control && (
          <FindReplace kind={kind} control={control} initial={replacing}
            onClose={() => (setReplacing(null), window.setTimeout(() => before.current?.focus({ preventScroll: true })))} />
        )}
        {ask && <AskWindow key={ask.title} ask={ask} onClose={() => (setAsk(null), window.setTimeout(() => before.current?.focus({ preventScroll: true })))} />}
        {told && <div className="toast" role="status">{t(told)}</div>}
      </>
    ),
    panel: chipWindows.panel,
  };
}
