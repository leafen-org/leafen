// The menu bar and the toolbar of a file read and not edited — one the person
// may only view, a phone's, or one held by another —: each kind's bar with what
// is done to the file itself, from the page and not the engine (a new file,
// open, a copy, share, download, a shortcut, details, print, comments, zoom,
// notices), what only an editor does greyed — a spreadsheet's Insert and Format
// greyed whole —, and a sheet's or a deck's toolbar with print and the 'View
// only' pill, which asks for edit access (ReadingPill.tsx); a document's has
// none. A file its viewer may see and not take has no download, copy or print.
// File › Download offers the editors' formats, made by the editor's engine out
// of sight (readingPrint.tsx), and a deck plays as a slideshow from what draws
// it (readingShow.ts).
import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import type { HangulHeld } from "@leafen/shared-web/hangulShut";
import type { Kind } from "../engine";

/** What is read: an Office file's kind, or a Hangul file, read as a document is. */
type Read = Kind | "hwp";
import { formatNumber, t, type MessageKey } from "../i18n";
import { accessibilityLine } from "./accessibilitySettings";
import { AskWindow } from "./AskWindow";
import { FindBox } from "./FindBox";
import { MenuBar } from "./MenuBar";
import { MenuSearch } from "./MenuSearch";
import { ToolBar } from "./ToolBar";
import "./menubar.css";
import { nowhere } from "./here";
import { firstOfTwo, pressed, twoPresses } from "./keys";
import { approvalsLine, dashboardLine, findKeys, helpMenuOf, labelsLine, offlineLine, restrictionsLine } from "./common";
import { epubOf, zippedPage } from "./bookFiles";
import { slideJpeg, slidesText } from "./slideFiles";
import { FunctionList, type Fn } from "./FunctionList";
import { CitationsPanel } from "../CitationsPanel";
import { ReadingReview } from "../ReadingReview";
import { readTools } from "../readingTools";
import { VariablesPanel } from "../VariablesPanel";
import { findInRead, ReadingFindReplace, stopFinding } from "./readingFind";
import { findInText, stopTextFinding } from "./readingTextFind";
import { usePrintHeld } from "../printHeld";
import type { Kept, Look } from "../readingPrint";
import type { Started } from "../SlideshowButton";
import { playDeck, slideShown } from "../readingShow";
import { useReadingDeck, type ReadingDeck } from "../ReadingDeck";
import { useReadingDoc, type ReadingDoc } from "../ReadingDoc";
import { ReadingSheetPanel, readingSheetLines, type SheetPanel } from "./readingSheet";
import { countHangul } from "./hangulCount";
import { onPhone } from "../wopi";
import { toastFor } from "../motion";
import { saidOf } from "../refusals";
import { presentationHere } from "../audience";
import { QuestionsHistory } from "../QuestionsHistory";
import { keepView, keptView, viewFromAccount } from "./viewKept";
import { deckModeMenus, deckModeTools } from "./deckModes";
import { docViewMenus } from "./docModes";
import { under, type Ask, type Do, type Doing, type EditorMode, type Here, type Line, type Menu, type Page, type Tool } from "./types";
import { sheetPagesOnItsOwn } from "./sheetPages";

const blanks: Record<Read, MessageKey> = { docx: "kind.document", xlsx: "kind.spreadsheets", pptx: "kind.presentation", hwp: "kind.hwp" };
const greyed = (label: MessageKey): Line => ({ label, do: () => undefined, off: () => true });
/** A line with lines under it, greyed with its arrow. */
const greyedUnder = (label: MessageKey): Line => ({ label, sub: [], off: () => true });

/** View › Live pointers: the others' shown, one's own greyed. */
const livePointers: Line = under("view.livePointers", [{ label: "view.othersPointers", keys: twoPresses("L", "C"), on: () => true, do: () => undefined },
  { label: "view.myPointer", keys: twoPresses("L", "M"), do: () => undefined, off: () => true }]);

/** Whether the sheet read shows its formula bar (the light view's top row), which a viewer may hide. */
const barShown = () => !document.querySelector(".office-stage > main.no-formula-bar");
/** Whether the sheet read shows its formulas in place of what they come to (the light view's show-formulas). */
const formulasShown = () => Boolean(document.querySelector(".office-stage > main.show-formulas"));
/** A viewer's View › Show: the formula bar and the formulas to show or hide; gridlines as they are. */
const shows: Line = under("view.show", [
  // The formula bar's side is the person's, kept as the editors keep it (viewKept.ts).
  { label: "view.formulaBar", on: barShown, do: () => keepView("xlsx", "formulaBar", !document.querySelector(".office-stage > main")?.classList.toggle("no-formula-bar")) },
  { label: "view.gridlines", on: () => true, do: () => undefined, off: () => true },
  { label: "view.formulas", on: formulasShown, do: () => document.querySelector(".office-stage > main")?.classList.toggle("show-formulas"), keys: "Ctrl+`" },
]);

/** The names of the workbook's hidden sheets, as the light view gives them once it has read the file. */
function hiddenSheets(): string[] {
  try {
    return JSON.parse(document.querySelector<HTMLElement>(".office-stage > main")?.dataset.hiddenSheets ?? "[]") as string[];
  } catch {
    return [];
  }
}
/** View › Hidden sheets, which tells a viewer their names: only an editor shows one again. */
const hidden: Line = {
  label: "view.hiddenSheets", textAt: () => t("view.hiddenSheetsCount", { n: hiddenSheets().length }), off: () => !hiddenSheets().length,
  sub: () => hiddenSheets().map((name) => ({ label: "menu.item" as MessageKey, text: name, do: () => undefined, off: () => true })),
};

/** The lines of the menus the keys run in the page that reads; copying is the browser's. */
const keyed = (lines: Line[]): { keys: string; do: Do; off?: (here: Here, page: Page) => boolean }[] => lines.flatMap((line) =>
  line === "line" ? [] : [...(line.keys && line.do && line.keys !== "Mod+C" ? [{ keys: line.keys, do: line.do, off: line.off }] : []), ...(Array.isArray(line.sub) ? keyed(line.sub) : [])]);

/** The sizes the zoom offers one who reads. */
const sizes = [50, 75, 90, 100, 125, 150, 200];

/** A sheet's or a deck's toolbar for one who reads: the menus' search, print, the zoom and 'View only', or the lock of a locked file its editor may let go of. */
const readingTools = (taken: boolean, editor: boolean, lock: ReactNode, zooms: Line[] = zoomLines): Tool[] => [
  { icon: "search", label: "menu.searchMenus", keys: "Alt+/", do: (doing) => doing.search() },
  { icon: "print", label: "menu.print", keys: "Mod+P", do: ({ asPdf }) => asPdf("print"), off: () => !taken },
  // A deck opens at Fit (ReadingDeck.tsx); a sheet at 100%.
  { shown: (here) => (here.view.fit ? t("view.fit") : `${typeof here.view.zoom === "number" ? here.view.zoom : 100}%`), label: "view.zoom", width: 75, fitted: true, lines: zooms },
  // One who may only read it asks for edit access by it; an editor reading it here is only told.
  lock ? { lock } : { told: "editor.readOnly", ask: editor ? undefined : ({ page }) => page.askAccess?.() },
];

/** File › Download's formats, the editors' (word.ts, sheets.ts, slides.ts) bar the engine's own export window: the file as it is, or one the engine makes. */
const formats = (kept: (what: Kept) => void): Record<Kind, Line[]> => ({
  docx: [
    { label: "format.docx", do: ({ page }) => page.download() },
    { label: "format.pdf", do: ({ asPdf }) => asPdf("keep") },
    ...(["odt", "txt", "rtf"] as const).map((ending): Line => ({ label: `format.${ending}`, do: ({ keep }) => keep("", {}, ending) })),
    // As the editors': the engine's web page zipped with its pictures beside it, and an EPUB publication of it (bookFiles.ts).
    { label: "format.htmlZip", do: () => kept({ ending: "html", into: { ending: "zip", make: zippedPage } }) },
    { label: "format.epub", do: () => kept({ ending: "html", into: { ending: "epub", make: epubOf } }) },
    { label: "format.md", do: ({ keep }) => keep("", {}, "md") },
  ],
  xlsx: [
    { label: "format.xlsx", do: ({ page }) => page.download() },
    { label: "format.ods", do: ({ page }) => page.download("ods") },
    { label: "format.pdf", do: ({ asPdf }) => asPdf("keep") },
    { label: "format.html", do: () => kept({ by: sheetPagesOnItsOwn }) },
    ...(["csv", "tsv"] as const).map((format): Line => ({ label: `format.${format}`, do: ({ keep }) => keep("file.saveBytes", { format }, format) })),
  ],
  pptx: [
    { label: "format.pptx", do: ({ page }) => page.download() },
    { label: "format.pdf", do: ({ asPdf }) => asPdf("keep") },
    // The editors' own lines (slideFiles.ts), run on the engine out of sight: the slides' words, the slide shown as a JPEG.
    { label: "format.txt", do: () => kept({ by: slidesText }) },
    { label: "format.jpg", do: () => kept({ by: slideJpeg }) },
    { label: "format.png", do: ({ keep }) => keep("file.render", { scale: 2 }, "png") },
  ],
});

/** View's lines of a deck read that show it otherwise (ReadingDeck.tsx). */
type DeckLines = Pick<ReadingDeck, "master" | "grid" | "notes" | "strip" | "zoom">;

/** View's lines of a document read that show it otherwise (ReadingDoc.tsx). */
type DocLines = Pick<ReadingDoc, "outline" | "layout" | "marks" | "zoom" | "comments">;

/**
 * What the menus of a file read do beyond its kind's own: a deck's and a document's View, a workbook's Data, a Hangul file's format and
 * its bytes, to count; another format made as File › Download makes it, and a workbook's Function list.
 */
type Beside = { deck: DeckLines; doc: DocLines; sheet: ReturnType<typeof readingSheetLines>; hwpx: boolean; bytes: () => Uint8Array | null;
  kept: (what: Kept) => void; functions: () => void; docTool: (which: DocTool) => void; mayComment: boolean };

/** A document's Tools that show it otherwise beside or over it (ReadingReview.tsx, CitationsPanel.tsx, VariablesPanel.tsx). */
type DocTool = "review" | "citations" | "variables" | "questions";

/** Help: the editors' lines, a workbook's Function list among them. */
const helps: Record<Read, MessageKey> = { docx: "help.documents", xlsx: "help.spreadsheets", pptx: "help.presentations", hwp: "help.documents" };

function readingMenus(kind: Read, taken: boolean, editor: boolean, held: HangulHeld | null, { deck, doc, sheet, hwpx, bytes, kept, functions, docTool, mayComment }: Beside): Menu[] {
  // A Hangul file read has no editor to make another format of it: the file as it is.
  const downloads = kind === "hwp" ? [{ label: hwpx ? "format.hwpx" : "format.hwp", do: ({ page }) => page.download() } as Line] : formats(kept)[kind];
  const helpMenu = helpMenuOf(helps[kind], kind === "xlsx" ? [{ label: "help.functions", do: functions }] : []);
  const copy: Line = { label: "menu.copy", do: () => void copyText(window.getSelection()?.toString() ?? ""), keys: "Mod+C", off: () => !taken };
  // A document's and a deck's, as their originals' viewers: greyed with nothing picked. A sheet always has a cell picked.
  const copyPicked: Line = { ...copy, off: () => !taken || held?.copying || !window.getSelection()?.toString() };
  // A document's viewer has no Approvals, Language or Page setup; nor have the others' Approvals.
  const words = kind === "docx" || kind === "hwp";
  const file: Menu = {
    label: "menu.file",
    lines: [
      under("menu.new", [
        { label: blanks[kind], do: ({ page }) => page.newFile() },
        { label: "menu.fromGallery", do: ({ page }) => page.gallery() },
      ]),
      { label: "menu.open", do: ({ page }) => page.open(), keys: "Mod+O" },
      // A workbook's Import, after Open: greyed, as it puts data in the file.
      ...(kind === "xlsx" ? [greyed("import.line")] : []),
      { label: "menu.makeCopy", do: ({ page }) => page.copy(), off: () => !taken },
      "line",
      under("menu.share", [
        { label: "menu.shareWithOthers", mark: "share", do: ({ page }) => page.share() },
        { label: "publish.title", mark: "web", do: ({ page }) => page.publish?.(), off: (_, page) => !page.publish },
      ]),
      under("menu.download", downloads, { off: () => !taken }),
      ...(editor ? [approvalsLine] : []),
      "line",
      labelsLine,
      { label: "menu.rename", do: ({ page }) => page.rename?.(), off: (_, page) => !page.rename },
      { label: "menu.move", do: ({ page }) => page.move?.(), off: (_, page) => !page.move },
      { label: "menu.shortcut", do: ({ page }) => page.shortcut() },
      { label: "menu.trash", do: ({ page }) => page.trash?.(), off: (_, page) => !page.trash },
      "line",
      under("menu.versions", [{ label: "menu.nameVersion", do: ({ page }) => page.nameVersion() }, { label: "menu.seeVersions", do: ({ page }) => page.versions() }],
        { off: () => !editor }),
      offlineLine,
      "line",
      { label: "menu.details", do: ({ page }) => page.details() },
      restrictionsLine,
      // What sets the file's pages greyed, print kept — a workbook's Settings in its place, a deck's after a rule.
      ...(kind === "xlsx" ? [greyed("sheets.settings")] : kind === "pptx" ? ["line" as const, greyed("menu.pageSetup")] : []),
      { label: "menu.print", do: ({ asPdf }) => asPdf("print"), keys: "Mod+P", off: () => !taken || Boolean(held?.printing) },
    ],
  };
  // The zoom list: a document's and a workbook's as wide as its sizes, a deck's as wide as the other lists.
  const zoom = under("view.zoom", zoomLines, kind === "pptx" ? {} : { fitted: true });
  const notices: Line = { label: "tools.notifications", do: ({ page }) => page.notifications() };
  const whole: Line = { label: "view.fullScreen", do: ({ page }) => page.fullScreen() };
  if (kind === "xlsx") {
    return [
      file,
      // What changes the sheet greyed, and Find and replace to find with.
      { label: "menu.edit", lines: [greyed("menu.undo"), greyed("menu.redo"), "line", greyed("menu.cut"), copy, greyed("menu.paste"), greyedUnder("menu.pasteSpecial"), "line",
        greyedUnder("menu.move"), greyedUnder("menu.delete"), "line", { label: "menu.findReplace", do: (doing) => doing.findReplace(), keys: findKeys }] },
      // The lines for a viewer; those the page read here can't do greyed (freeze, group). Comments ▸: hiding and folding the
      // marks in cells, which the sheet read here draws none of, greyed.
      { label: "menu.view", lines: [shows, greyedUnder("view.freeze"), greyedUnder("view.group"),
        under("menu.comments", [greyed("view.hideComments"), greyed("view.minimizeComments"), "line", { label: "view.allComments", do: ({ page }) => page.comment() }]),
        "line", hidden, "line", zoom, whole] },
      { label: "menu.insert", lines: [], off: true },
      { label: "menu.format", lines: [], off: true },
      // A viewer's Data: sorting, the named ranges and a column's stats for the reader's screen alone (readingSheet.tsx); what changes the
      // sheet greyed. Data analysis would be an assistant's, and none is built in; the editors' Optimization is the engine's Solver, which
      // writes its answer into the cells. Filter views wait for the editors'.
      { label: "menu.data", lines: [greyed("data.analysis"), greyed("data.optimize"), "line", sheet.sort, greyedUnder("data.sortRange"), "line", greyed("data.filter"),
        greyedUnder("data.groupView"), greyed("data.filterView"), greyed("insert.slicer"), "line", sheet.names, greyed("data.namedFunctions"), greyed("data.randomize"), "line",
        sheet.stats, greyed("data.validation"), greyedUnder("data.cleanUp"), greyed("data.split"), greyed("chips.extract")] },
      // What checks or changes the sheet greyed, the file's notification settings as its editors have them (a viewer may ask to be told of edits too),
      // its Accessibility as the editors' (the screen reader's mirror of the words).
      { label: "menu.tools", lines: [greyedUnder("tools.check"), greyedUnder("tools.suggestionControls"), greyedUnder("tools.calculation"), "line",
        under("tools.notifications", [{ label: "notices.editLine", do: ({ page }) => page.notifications("rules") }, { label: "notices.commentLine", do: ({ page }) => page.notifications() }]),
        accessibilityLine("xlsx"), "line", dashboardLine] },
      helpMenu,
    ];
  }
  // A deck's: what changes the file greyed, all of it to pick, copy and select all; a document's viewer has those two alone.
  const selectAll: Line = { label: "menu.selectAll", do: () => readAll(), keys: "Mod+A", off: () => !taken || Boolean(held?.copying) };
  const edit: Menu = { label: "menu.edit", lines: words ? [copyPicked, "line", selectAll] : [greyed("menu.undo"), greyed("menu.redo"), "line", greyed("menu.cut"), copyPicked,
    greyed("menu.paste"), greyed("menu.pastePlain"), "line", selectAll, greyed("menu.delete"), greyed("menu.duplicate"), "line", greyed("menu.findReplace")] };
  // A presentation's viewer has in Tools their own settings, what checks or mends the deck greyed; one who may comment on it its Q&A
  // history and their notifications of it too. Its View plays the slideshow and lays the deck out (ReadingDeck.tsx). A deck's comments: hidden
  // or shown beside its slides, none drawn by what reads it — greyed, Expand ticked —, all of them in the side pane. The others' pointers
  // live: shown — none come, as one person edits a file at a time —, one's own greyed.
  const slides: Line[] = [{ label: "editor.present", do: ({ page }) => page.present(), keys: "Mod+Enter" }, greyed("slides.motion"), deck.master,
    under("menu.comments", [greyed("view.hideComments"), { label: "menu.expandComments", on: () => true, off: () => true }, "line",
      { label: "view.allComments", keys: "Mod+Alt+Shift+A", do: ({ page }) => page.comment() }]),
    "line", deck.grid, livePointers, "line", deck.notes, deck.strip, "line", under("view.zoom", deck.zoom), whole];
  // A document's View: Mode and Text width greyed, the outline, the print layout and the non-printing characters as the person keeps them
  // (ReadingDoc.tsx), and its zoom. A Hangul file's pages are drawn whole by what draws them: those three greyed.
  const hangul = kind === "hwp";
  // The three ways of showing a document's suggestions and comments beside its pages (ReadingMargin.tsx), Expand ticked as it
  // opens; a Hangul file's pages have none beside them: greyed. All of them, the drive's, in the side pane.
  const commentLines: Line[] = [...(hangul ? [greyed("view.hideComments"), greyed("view.minimizeComments"), { label: "menu.expandComments", on: () => true, off: () => true } as Line]
    : doc.comments), "line", { label: "view.allComments", keys: "Mod+Alt+Shift+A", do: ({ page }) => page.comment() }];
  const pages: Line[] = [greyedUnder("menu.mode"), under("menu.comments", commentLines),
    hangul ? greyed("menu.outline") : doc.outline, "line", greyedUnder("view.textWidth"), "line", ...(hangul ? [greyed("view.printLayout"), greyed("view.marks")] : [doc.layout, doc.marks]),
    "line", hangul ? zoom : under("view.zoom", doc.zoom, { fitted: true })];
  // A document's Tools: the suggested edits gone through, the document compared with another into a new one of the person's own, as an
  // editor does, where they may copy it, its citations and its variables seen, read of the file itself; Linked objects greyed.
  const docTools: Line[] = [{ label: "tools.wordCount", do: ({ ask }) => countWords(ask) }, { label: "tools.suggestions", keys: twoPresses("O", "U"), do: () => docTool("review") },
    { label: "tools.compareLine", do: ({ page }) => page.compare?.(), off: (_, page) => !taken || !page.compare },
    { label: "tools.citations", do: () => docTool("citations") }, { label: "chips.variables", do: () => docTool("variables") }, greyed("tools.linkedObjects"),
    "line", notices, accessibilityLine("docx"), "line", dashboardLine];
  return [
    file,
    edit,
    { label: "menu.view", lines: kind === "pptx" ? slides : pages },
    // A Hangul file's words are counted from its text, an HWPX file's (hangulCount.ts): its pages drawn set each letter apart.
    { label: "menu.tools", lines: hangul ? [{ label: "tools.wordCount", do: ({ ask }) => countHangulRead(ask, bytes()), off: () => !hwpx }, "line", notices, "line", dashboardLine]
      : words ? docTools : [greyedUnder("tools.spellCheck"), greyed("tools.linkedObjects"), ...(mayComment ? [{ label: "qa.history", do: () => docTool("questions") } as Line] : []), "line",
        ...(mayComment ? [notices] : []), accessibilityLine("pptx"), "line", dashboardLine] },
    helpMenu,
  ];
}

/** The file as it is read, in the editor's stage. */
const shown = (): HTMLElement | null => document.querySelector<HTMLElement>(".office-stage > main:not([hidden])");

/** Picks all of what is read. */
function readAll() {
  const read = shown();
  if (read) window.getSelection()?.selectAllChildren(read);
}

/** Shows what is read at a size, its pages larger or smaller; the toolbar tells the size. */
function zoomTo(percent: number) {
  const read = shown();
  if (read) read.style.setProperty("zoom", String(percent / 100));
  window.dispatchEvent(new CustomEvent("leafen:reading-zoom", { detail: percent }));
}

const zoomLines: Line[] = sizes.map((percent) => ({ label: "menu.item" as MessageKey, text: `${percent}%`, do: () => zoomTo(percent) }));

/** Tools › Word count of what is read: its words and letters. */
function countWords(ask: (asked: Ask) => void) {
  const words = shown()?.innerText ?? "";
  const counted: [MessageKey, number][] = [
    ["count.words", words.split(/\s+/).filter(Boolean).length],
    ["count.letters", words.replace(/\n/g, "").length],
    ["count.lettersOnly", words.replace(/\s/g, "").length],
  ];
  ask({ title: "tools.wordCount", fields: [], press: "ask.done", then: () => undefined, told: counted.map(([label, n]) => [label, formatNumber(n)]) });
}

/** Tools › Word count of an HWPX file read, from its text, as the Hangul editor counts it. */
async function countHangulRead(ask: (asked: Ask) => void, bytes: Uint8Array | null) {
  if (!bytes) return;
  const pages = document.querySelectorAll(".office-stage > main.hwp-pages .hwp-page").length;
  const { words, charactersWithSpaces, characters } = await countHangul(bytes, pages);
  const counted: [MessageKey, number][] = [["count.pages", pages], ["count.words", words], ["count.letters", charactersWithSpaces], ["count.lettersOnly", characters]];
  ask({ title: "tools.wordCount", fields: [], press: "ask.done", then: () => undefined, told: counted.map(([label, n]) => [label, formatNumber(n)]) });
}

/** The reading menus and toolbar, or none where the file is edited; and how a deck read plays as a slideshow. */
export function useReadingMenus({ kind, page: filePage, reading, taken, held = null, editor, comments: mayComment = false, lock = null, prints, base, hwpx = false, mode = "editing" }: {
  kind: Read | null;
  /** A presentation its editor reads in Commenting or Viewing, or a document in Viewing, which has those modes' menus (deckModes.ts, docModes.ts). */
  mode?: EditorMode;
  /** A Hangul file read is HWPX, the format it downloads in. */
  hwpx?: boolean;
  page: Page;
  /** The file is shown to read. */
  reading: boolean;
  /** The person may take the file: download, copy and print it. */
  taken: boolean;
  /** What a Hangul file's maker holds back of it from everyone, saving it for distribution (heldReading.ts). */
  held?: HangulHeld | null;
  /** The person may edit the file, though it is read here (a phone's, one held by another, or one locked). */
  editor: boolean;
  /** The person may comment on the file. */
  comments?: boolean;
  /** A workbook's or a presentation's lock, for who may let go of it (fileLock.tsx). */
  lock?: ReactNode;
  /** Prints the file, and makes it in another format, as its editors do, or reads something of it in their engine (readingPrint.tsx); the bytes read. */
  prints: { print: () => void; keep: (what: Kept) => void; look: Look; bytes: () => Uint8Array | null };
  /** Where the package that draws it is. */
  base: string | null;
}): { bar: ReactNode; tools: ReactNode; present: (from?: Started) => void; panel: ReactNode } {
  const { print, keep, look, bytes } = prints;
  // Help › Function list of a workbook read: the editor's functions, read of its engine out of sight, null while they come.
  const [functionList, setFunctionList] = useState<Fn[] | null | undefined>(undefined);
  const functions = useCallback(() => {
    setFunctionList(null);
    void look((control) => control.execute("formulas.functions", {}) as Promise<Fn[]>).then((list) => setFunctionList(list ?? undefined));
  }, [look]);
  // A deck read plays from the slide in view, or the first, drawn as it is read.
  const present = useCallback((from: Started = "shown") => {
    const file = bytes();
    if (kind === "pptx" && base && file) playDeck(base, file, from === "start" ? 0 : slideShown());
  }, [kind, base, bytes]);
  const page = useMemo((): Page => ({ ...filePage, present }), [filePage, present]);
  // A deck's matches are counted from its slides' words in the file.
  const findText = useCallback((text: string) => findInText(text, kind === "pptx" ? bytes() : null), [kind, bytes]);
  const [asked, setAsked] = useState<Ask | null>(null);
  // What a window's work failed with, said at the foot of the page once the window is gone.
  const [failed, setFailed] = useState("");
  useEffect(() => {
    if (!failed) return;
    const timer = window.setTimeout(() => setFailed(""), toastFor);
    return () => window.clearTimeout(timer);
  }, [failed]);
  const [searching, setSearching] = useState(false);
  // A workbook's ⌘F box and its Find and replace window (readingFind.tsx); the times another sheet was shown, to find in it anew.
  const [finding, setFinding] = useState(false);
  const [replacing, setReplacing] = useState(false);
  const [sheetsShown, setSheetsShown] = useState(0);
  const [zoom, setZoom] = useState<number | "fit">(100);
  useEffect(() => {
    const told = (event: Event) => setZoom((event as CustomEvent<number | "fit">).detail);
    window.addEventListener("leafen:reading-zoom", told);
    return () => window.removeEventListener("leafen:reading-zoom", told);
  }, []);
  const doing = useMemo((): Doing => {
    const none = () => undefined;
    return {
      run: async () => undefined, ask: setAsked, link: none, note: none, picture: none, paste: none, copied: none, search: () => setSearching(true), page,
      findReplace: () => (setFinding(false), setReplacing(true)),
      // A command's bytes, or with none the file saved with that ending.
      keep: (command, params, ending) => keep(command ? { command, params, ending } : { ending }),
      asPdf: (way) => (way === "print" ? print() : keep({ pdf: true })),
    };
  }, [page, print, keep]);
  // A deck read on a computer is laid out by ReadingDeck.tsx; a phone's reads its slides one under another.
  const deck = useReadingDeck({ on: reading && kind === "pptx" && !onPhone(), base, bytes });
  const { master, grid, notes, strip, zoom: deckZoom, zoomTools: deckZoomTools } = deck;
  // A document read on a computer is laid out by ReadingDoc.tsx, its outline beside it; a phone's reads its pages as wide as the screen.
  const doc = useReadingDoc({ on: reading && kind === "docx" && !onPhone(), bytes, plain: mode === "viewing" });
  const { outline, layout, marks, zoom: docZoom, comments } = doc;
  // A workbook read shows its formula bar or not as the person keeps it.
  useEffect(() => {
    if (reading && kind === "xlsx") void viewFromAccount().then(() => document.querySelector(".office-stage > main")?.classList.toggle("no-formula-bar", keptView("xlsx").formulaBar === false));
  }, [reading, kind]);
  // A workbook read's side panel: its named ranges, or a column's stats.
  const [sheetPanel, setSheetPanel] = useState<SheetPanel | null>(null);
  const sheet = useMemo(() => readingSheetLines(setSheetPanel, () => setAsked), []);
  // A document's suggested edits gone through, or its citations or variables beside it.
  const [docTool, setDocTool] = useState<DocTool | null>(null);
  const tools = useMemo(() => readTools(bytes), [bytes]);
  const menus = useMemo(() => {
    const read = kind ? readingMenus(kind, taken, editor, held,
      { deck: { master, grid, notes, strip, zoom: deckZoom }, doc: { outline, layout, marks, zoom: docZoom, comments }, sheet, hwpx, bytes, kept: keep, functions, docTool: setDocTool, mayComment }) : [];
    if (mode === "viewing" && kind === "docx") return docViewMenus(read);
    return kind === "pptx" && (mode === "commenting" || mode === "viewing") ? deckModeMenus(mode, read) : read;
  }, [kind, taken, editor, held, master, grid, notes, strip, deckZoom, outline, layout, marks, docZoom, comments, sheet, hwpx, bytes, keep, functions, mode, mayComment]);
  const toolBar = useMemo(() => {
    const tools = readingTools(taken, editor, lock, kind === "pptx" ? deckZoomTools : undefined);
    return kind === "pptx" && (mode === "commenting" || mode === "viewing") ? deckModeTools(mode, tools) : tools;
  }, [kind, mode, taken, editor, lock, deckZoomTools]);
  const here: Here = useMemo(() => ({ ...nowhere, view: { ...nowhere.view, zoom: zoom === "fit" ? undefined : zoom, fit: zoom === "fit" ? "window" : "" } }), [zoom]);
  // The keys beside the menus' lines; not in a box written in.
  useEffect(() => {
    if (!reading) return;
    const lines = [...menus.flatMap(({ lines, off }) => (off ? [] : keyed(lines))), { keys: "Alt+/", do: (doing: Doing) => doing.search() }];
    const press = (event: KeyboardEvent) => {
      // ⌘F is the page's box: the browser's would find only the rows or slides drawn. A Hangul file's pages are drawn whole,
      // their words set letter by letter, which the browser's own finding reads as it did.
      if (kind !== "hwp" && pressed("Mod+F", event)) {
        event.preventDefault();
        event.stopImmediatePropagation();
        return setFinding(true);
      }
      if (event.target instanceof Element && event.target.closest("input, textarea, [contenteditable], .dialog")) return;
      const line = lines.find(({ keys }) => pressed(keys, event));
      if (!line && lines.some(({ keys }) => firstOfTwo(keys, event))) return void (event.preventDefault(), event.stopImmediatePropagation());
      if (!line || ("off" in line && line.off?.(here, page))) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      void line.do(doing);
    };
    window.addEventListener("keydown", press, true);
    return () => window.removeEventListener("keydown", press, true);
  }, [reading, kind, menus, here, page, doing]);
  usePrintHeld(reading && (!taken || Boolean(held?.printing)));
  // Another sheet shown while the box is open is looked in anew.
  useEffect(() => {
    const tabs = finding ? document.querySelector(".office-stage > nav.sheets") : null;
    const shown = () => setSheetsShown((now) => now + 1);
    tabs?.addEventListener("click", shown);
    return () => tabs?.removeEventListener("click", shown);
  }, [finding]);
  if (!reading || !kind) return { bar: null, tools: null, present, panel: null };
  const act = (what: Do) => void what(doing);
  return {
    bar: (
      <>
        <MenuBar menus={menus} here={here} page={page} onDo={act} />
        {asked && <AskWindow ask={asked} onClose={() => setAsked(null)} onFailed={(error) => setFailed(saidOf(error))} />}
        {failed && <div className="toast" role="status">{failed}</div>}
        {searching && <MenuSearch kind={kind === "hwp" ? "docx" : kind} menus={menus} here={here} page={page} korean={false} engine={false} onDo={act} onRun={() => undefined} onClose={() => setSearching(false)} />}
        {finding && kind === "xlsx" && (
          <FindBox kind={kind} find={findInRead} again={sheetsShown} onMore={() => (stopFinding(), setFinding(false), setReplacing(true))} onClose={() => (stopFinding(), setFinding(false))} />
        )}
        {finding && kind !== "xlsx" && <FindBox kind={kind === "hwp" ? "docx" : kind} find={findText} onClose={() => (stopTextFinding(), setFinding(false))} />}
        {replacing && <ReadingFindReplace onClose={() => setReplacing(false)} />}
        {functionList !== undefined && <FunctionList functions={functionList} onClose={() => setFunctionList(undefined)} />}
        {docTool === "review" && kind === "docx" && <ReadingReview onClose={() => setDocTool(null)} />}
        {deck.node}
        {doc.node}
      </>
    ),
    tools: kind === "docx" || kind === "hwp" ? null : <ToolBar tools={toolBar} here={here} page={page} onDo={act} />,
    present,
    panel: sheetPanel && kind === "xlsx" ? <ReadingSheetPanel key={sheetPanel} panel={sheetPanel} onClose={() => setSheetPanel(null)} />
      : docTool === "citations" && kind === "docx" ? <CitationsPanel control={tools} reading onClose={() => setDocTool(null)} />
      : docTool === "questions" && kind === "pptx" && presentationHere() ? <QuestionsHistory fileId={presentationHere()!} onClose={() => setDocTool(null)} />
      : docTool === "variables" && kind === "docx" ? <VariablesPanel engine={tools.execute} ask={setAsked} ran={() => undefined} reading onClose={() => setDocTool(null)} />
      : null,
  };
}
