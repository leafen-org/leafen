// What the menu bar and the toolbar over an engine are made of: lines in their
// order, each running the engine's own command for it, or doing something to
// the file as the page around the engine does. A line the engine has no command
// for isn't there.
import type { CSSProperties, ReactNode } from "react";
import type { DrivePaneKind } from "../DrivePane";
import type { MessageKey } from "../i18n";
import type { Special } from "./carriedCells";
import type { Chip, ChipKind } from "./chipSources";
import type { FileResource } from "../filesWire.generated";

/** How the place the person is at is written, in one shape for the three engines. */
export type Here = {
  /** Whether the caret is in an equation (the word processor's). */
  equation?: boolean;
  /** Whether an object — a picture, a chart, a shape — is chosen in a document, and whether it is a picture. */
  object?: boolean;
  picture?: boolean;
  /** The colours of the text and of its highlight or the cell's fill where the person is, RRGGBB; null for none set. */
  colours?: { text?: string | null; fill?: string | null };
  /** A workbook's sheets hidden, which View › Hidden sheets shows again. */
  hiddenSheets?: { index: number; name: string }[];
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  strike?: boolean;
  superscript?: boolean;
  subscript?: boolean;
  smallCaps?: boolean;
  bullets?: boolean;
  numbering?: boolean;
  wrap?: boolean;
  font?: string;
  size?: number | null;
  /** A document's paragraph style, a workbook's number format. */
  style?: string;
  align?: string | null;
  /** The document's paragraph the person is in reads from the right: `align` says where its lines stand on the page all the same. */
  rightward?: boolean;
  valign?: string | null;
  /** Something is picked that can be written or drawn in: a slide's object, or its text. */
  picked: boolean;
  /** Nothing is selected to cut, copy or delete: a caret alone in a document, nothing picked on a slide nor in the list of slides. */
  nothing?: boolean;
  /** The keys are in a box of the engine's — a cell being typed in, a comment's card, a window — and not in the document. */
  boxed?: boolean;
  /** The words of one of a slide's objects are being written, or its notes. */
  words?: boolean;
  /** They are in a table. */
  table?: boolean;
  /** In a document's table: the cell is merged with others, and more than one cell is chosen. */
  merged?: boolean;
  cells?: boolean;
  /** In a document's list: the level the paragraph is at, and whether that level is numbered (not bulleted). */
  list?: { level: number; numbered: boolean };
  /** The layouts the presentation has for a slide, by its own names. */
  layouts?: string[];
  /** In a document, the paragraph or table of its body the caret is in, by its place from 0; none in a header, a footer or a note. */
  block?: number;
  /** What the engine's window shows — its ruler, its gridlines —, by the engine's own names. */
  view: Record<string, unknown>;
};

/** What of it a key takes, copies or cuts. */
export type Chosen = Pick<Here, "picked" | "nothing" | "boxed" | "words" | "object">;

export type Choice = { value: string; label: string };
export type Field = {
  /** Its first words all chosen as the window opens: they stand in for the name asked for. */
  chosen?: true;
  name: string;
  label: MessageKey;
  /** What it is called where it is no word of the screens' — an engine's own name for a value —, in place of the label. */
  text?: string;
  /** "check" is a box ticked or not, its value "true" or "false". */
  kind?: "text" | "number" | "choice" | "lines" | "check";
  value?: string;
  choices?: Choice[];
  least?: number;
  most?: number;
  /** The most letters it takes, as the server's limit says. */
  longest?: number;
  /** A number with figures after its point, as a length in centimetres: 1.27. */
  decimals?: true;
  /** A heading over it, where a window parts its fields: Margins over a header's and a footer's place. */
  heading?: MessageKey;
  /** Under a box ticked or not: what it is for, and where its ? leads, to read more of it. */
  about?: MessageKey | MessageKey[];
  help?: Further;
  /** Left empty, it is left out. */
  optional?: boolean;
  placeholder?: string;
};
/** Where something is read more of: the guide's page, and what its link says. */
export type Further = { label: MessageKey; href: string };
/** A small window that asks for what a command needs. */
export type Ask = {
  title: MessageKey;
  /** Its title with a name in it, already in the screen's words. */
  titled?: string;
  fields: Field[];
  /** What it says rather than asks. */
  told?: [MessageKey, string][];
  /** A sentence it says under its title, and whether it offers Cancel with no field to fill: a question before a step. */
  says?: MessageKey;
  /** The same with a figure in it, already in the screen's words. */
  said?: string;
  /** A link under its fields, to read more. */
  further?: Further;
  cancel?: true;
  press?: MessageKey;
  /** The command it asks for: a protected sheet that wouldn't take it is told of, and the window doesn't open. */
  runs?: string;
  /** It stays, its buttons off and a spinner beside them, till what was asked is done, as in File › Import. */
  waits?: true;
  then: (values: Record<string, string>) => unknown;
};

/** What the page does to the file itself, around the engine. */
export type Page = {
  /** A new blank file of the kind, opened beside; with "table", a table put in its first cell as it opens (a spreadsheet's New › Table). */
  newFile: (then?: "table") => void;
  gallery: () => void;
  open: () => void;
  copy: () => void;
  /** A presentation's Make a copy › Selected slides: the window, the file and the slides chosen read from the engine as it is pressed; null where the kind has none. */
  copySlides: ((make: () => Promise<{ bytes: Uint8Array; keep: number[] }>) => void) | null;
  share: () => void;
  /** The file as the drive has it, or a workbook made an OpenDocument spreadsheet of it ("ods"), what that leaves out said. */
  download: (as?: "ods") => void;
  rename: (() => void) | null;
  move: (() => void) | null;
  shortcut: () => void;
  trash: (() => void) | null;
  nameVersion: () => void;
  versions: () => void;
  /** Whether the person asked for the file to open without the server here, and asks for it or no longer, where this device keeps files (`ready`); null where they may not keep it. */
  offline: { on: boolean; ready: boolean; turn: () => void } | null;
  details: () => void;
  comment: () => void;
  present: () => void;
  fullScreen: () => void;
  keys: () => void;
  templates: (() => void) | null;
  /** Compares the document with another of the drive (Compare documents); null where the kind has none. */
  compare: (() => void) | null;
  /** The citations side sheet (Citations); null where the kind has none. */
  citations: (() => void) | null;
  /** Format › Alternating colours' side sheet (AlternatingPanel.tsx); null where the kind has none. */
  alternating: (() => void) | null;
  /** Which of the file's comments the person is told of, and in a document its edits (Notification settings); a spreadsheet's edit rules apart. */
  notifications: (which?: "rules") => void;
  /** The font list's More fonts window. */
  fonts: () => void;
  /** The file's activity dashboard. */
  activity: () => void;
  /** One of the drive's panes for the file: its approvals, its labels, the limits on it. */
  pane: (which: DrivePaneKind) => void;
  /** Share › Publish to the web. */
  publish: (() => void) | null;
  /** Asks for signatures on the document, where the organization lets the person; null where not. */
  sign: (() => void) | null;
  /** Asks the owner for more access to a file the person may only read or comment on; null where they may edit it. */
  askAccess: (() => void) | null;
  /** Folds a document editor's outline sidebar shown, or unfolds it, and says which it is (menus/useEditorOutline.tsx). */
  outline?: { shown: boolean; toggle: () => void };
  /** A document's or a presentation's View › Mode, where it is edited (editorModes.tsx). */
  mode?: { now: () => EditorMode; set: (mode: EditorMode) => void };
  /** Gives the workbook a locale of its own, as File › Settings does (sheetFileLocale.ts); none where the person may not change the file. */
  locale?: ((tag: string) => Promise<void>) | null;
};

/** What an editor may be put in: a document's Suggesting, and a presentation's Commenting. */
export type EditorMode = "editing" | "suggesting" | "commenting" | "viewing";

/** A file of the drive, as its picker hands it. */
export type DriveFile = Pick<FileResource, "id" | "name" | "mimeType">;

/** A picture for the file, as the engines take one. */
export type Picture = { name: string; mime: string; base64: string };

export type Doing = {
  /** Runs one of the engine's commands and goes back to the page written in. */
  run: (command: string, params?: object) => Promise<unknown>;
  ask: (window: Ask) => void;
  /** Says what a line did, for a moment at the window's foot, with a button that undoes it where it can be. */
  tell?: (words: string, undo?: () => void) => void;
  /** Edit › Find and replace (FindReplace.tsx), what is sought filled in where given. */
  findReplace: (text?: string) => void;
  /** Opens the page's link box (LinkBox.tsx) over what is chosen. */
  link: () => void;
  /** Opens the emoji window (EmojiWindow.tsx) by what is written, the one picked put in there. */
  emoji?: () => unknown;
  /** Parts the text of the cells chosen into columns, the box of its separators under them (SplitBox.tsx). */
  split?: () => unknown;
  /** Opens a sheet's note box (NoteBox.tsx) by the cell chosen. */
  note: () => void;
  /** Runs a command that answers with a file in another format, for the person to keep, named as download.ts says. */
  keep: (command: string, params: object, ending: string) => void;
  /** A file the engine makes of the one open, by a command handing it over under `path`; null where it can't. */
  made?: (path: string, command: string, params?: object) => Promise<Uint8Array | null>;
  /** Hands the person a file the page made of this one, named for it, "." and `ending` after its name. */
  give?: (bytes: Uint8Array, ending: string) => void;
  /** The file's whole name, which files kept from it are named after (download.ts). */
  stem?: string;
  /** The file's bytes as last opened or saved, where its parts are read (a document's default font). */
  bytes?: () => Uint8Array | null;
  /** The file as a PDF, to print (a workbook's sheet shown) or to keep (all of it). */
  asPdf: (way: "print" | "keep") => void;
  /** A picture from the person's computer, as the engines take one. */
  picture: (then: (picture: Picture) => unknown) => void;
  /** A picture from the drive, as Insert › Image › Drive picks one. */
  drivePicture?: (then: (picture: Picture) => unknown) => void;
  /** One the computer's camera takes, as Insert › Image › Camera (CameraWindow.tsx). */
  cameraPicture?: (then: (picture: Picture) => unknown) => void;
  /** A file of the drive of the types given, with its bytes, as File › Import picks one (pictureWindows.tsx). */
  driveFile?: (types: string[], title: MessageKey, then: (file: DriveFile, bytes: Uint8Array) => unknown) => void;
  /** One read from an address, as Insert › Image › By URL (UrlPicture.tsx). */
  urlPicture?: (then: (picture: Picture) => unknown) => void;
  /** A line drawn on a presentation's slide with the pointer, as Insert › Line › Curve, Polyline and Scribble (SlideDrawing.tsx). */
  draw?: (kind: "curve" | "polyline" | "scribble") => void;
  paste: (plain: boolean) => void;
  /** A workbook's Paste special (pasteCells.ts), whichever tab or program what is pasted was copied in. */
  pasteSpecial?: (special: Special) => unknown;
  copied: (cut: boolean) => void;
  /** Opens the menus' search (MenuSearch.tsx). */
  search: () => void;
  page: Page;
  /** Where the person is now, as the menus were drawn with: a toggle's side. */
  here?: () => Here;
  /** Smart chips' windows (useChipWindows.tsx). */
  chips?: ChipWindows;
};
/** The windows smart chips are put in with, and the engine asked without a word to the person where it refuses. */
export type ChipWindows = {
  pick: (kind: ChipKind, then: (chip: Chip) => unknown) => void;
  dropdown: (then: (items: string[]) => unknown) => void;
  panel: (which: "variables" | "extract" | "questions" | "templates" | "columnStats" | "cleanup" | "themeColours" | "linkedObjects" | "prebuilt" | "chart" | "themes" | "rules" | "motion" | "transition" | "animation" | "accessibility") => void;
  /** A window of its own over the file: a presentation's Edit guides (GuidesWindow.tsx), a document's Review suggested edits (EditorReview.tsx). */
  window?: (which: "guides" | "review") => void;
  /** A presentation's Print preview (SlidesPreview.tsx): its pages made by the engine's print, kept by `give`. */
  preview?: (make: (printed: object) => Promise<Uint8Array>, give: (bytes: Uint8Array) => void) => void;
  /** Import chart (ChartImport.tsx) over a spreadsheet of the drive chosen; `back` chooses another. */
  importChart?: (file: DriveFile, bytes: Uint8Array, back: () => void) => void;
  engine: (command: string, params?: object) => Promise<unknown>;
  /** The person an address is, as the drive finds them. */
  person: (email: string) => Promise<Chip | null>;
};
export type Do = (doing: Doing) => unknown;
/** The engine asked without a word to the person where it refuses — a row past a table's last, a style the file hasn't —, as a line reads its way. */
export const quietly = (doing: Doing): ((command: string, params?: object) => Promise<unknown>) => doing.chips?.engine ?? doing.run;
/** A gradient as the slide engine takes one: from the first stop's colour to the last's. */
export type Gradient = { stops: [number, string][]; kind: "linear" | "radial"; angle?: number; focus?: [number, number, number, number] };

/** Lines, or those there are where the person is. */
export type Lines = Line[] | ((here: Here) => Line[]);
export type Line =
  | "line"
  | {
      label: MessageKey;
      /** What stands for the label where it is no word of the screens': 125%, SUM. */
      text?: string;
      /** The label as where the person is makes it: "Hidden sheets (2)". */
      textAt?: (here: Here, page?: Page) => string;
      /** The part of its words set in bold, as a chosen column's in "Sort sheet by column A (A to Z)". */
      strong?: (here: Here) => string;
      do?: Do;
      sub?: Lines;
      /** Its lines under it are as wide as their words, as the zoom list's, not as wide as its other lists beside a line. */
      fitted?: true;
      /** The engine's shortcut, "Mod+Shift+V". */
      keys?: string;
      /** The page answers the keys itself, not the engine: those the page has over its document (⌘O, ⌘P, ⌥/). */
      own?: true;
      /** Where those keys are the line's; elsewhere they are the engine's: ⌘⇧↑ moves a slide chosen in the list, and chooses words in a text. */
      ownWhen?: (here: Here) => boolean;
      /** A list's heading above its lines, nothing to press. */
      heading?: true;
      /** Other keys the page answers for the line, which its menu doesn't show: Word's ⇧F7 for its Thesaurus beside ⌘⇧Y. */
      alsoKeys?: string;
      /** An example beside it, as a number format shows. */
      hint?: string;
      /** What it does, in a smaller line under its name, as a mode says. */
      note?: MessageKey;
      /**
       * Commands the line runs only to finish what it put in — a picture placeholder's shape — or to read what its window
       * shows — the file as it is now —: their own names find them, not the line (reach.ts).
       */
      finishing?: string[];
      /** A mark before the line's words, where it helps: a shape's outline. */
      mark?: ToolIcon;
      /** On, a marked line is ticked at its end in the menu bar's lists too, as a presentation's modes. */
      endCheck?: true;
      on?: (here: Here, page: Page) => boolean;
      /** Lit as the value in force, as the toolbar's lists light the zoom, style or font the text is at. */
      lit?: (here: Here) => boolean;
      /** Its words drawn as what it puts, as the font list names each font in it. */
      look?: CSSProperties;
      off?: (here: Here, page: Page) => boolean;
      /** Left out of its menu of the bar where the page has nothing for it, as Insert › Templates without a default template. */
      hidden?: (page: Page) => boolean;
      /** A grid to pick a table's size in. */
      grid?: (rows: number, columns: number) => Do;
      /** The palette to pick a colour in; null for none. */
      colour?: {
        pick: (colour: string | null) => Do;
        /** The line that takes the colour away, at the top or, as a slide's Transparent, at the foot. */
        none?: MessageKey; noneLast?: true;
        /** The colour where the person is, checked in the palette. */
        current?: (here: Here) => string | null | undefined;
        /** The file's theme colours: a sheet's eight under the palette, a slide's ten over it. */
        theme?: "sheets" | "slides";
        /** A slide's fill: the Gradient tab beside the Solid one. */
        gradient?: (gradient: Gradient) => Do;
      };
      /** A grid of marks to pick one of: each shown as its first, picked as its second. */
      symbols?: { chars: [string, string][]; pick: (value: string) => Do };
      /** A row of the toolbar's marks to pick one of, as the Align list: the one where the person is pressed. */
      icons?: { icon: ToolIcon; label: MessageKey; do: Do; on?: (here: Here) => boolean }[];
      /** Tiles of a list's looks, for the list galleries: each a list of five lines at levels 1, 2, 2, 3 and 1, and their marks. */
      tiles?: { label: MessageKey; marks: [string, string, string, string, string]; do: Do }[];
      /** Tiles drawn as what they put in (DrawnTiles.tsx), so many to a row. */
      drawn?: { columns: number; tiles: DrawnTile[] };
    };
/** The pictures drawn tiles show (DrawnTiles.tsx). */
export type Drawing =
  | "tocNumbers" | "tocDots" | "tocLinks" | "headerAll" | "headerSecond" | "footerAll" | "footerSecond" | "checkStrike" | "checkPlain";
/** A tile drawn as what it puts in, or a mark of a list's in it. */
export type DrawnTile = {
  label: MessageKey; picture?: Drawing; glyph?: string; do: Do; on?: (here: Here) => boolean;
  /** A presentation's layout by the name the file has for it, said under its picture (slideLayouts.ts). */
  layout?: string;
};
/**
 * A menu of the bar; `off`, the whole of it greyed and shut, as Insert and Format for one who only reads, or Slide while
 * the theme builder is open.
 */
export type Menu = { label: MessageKey; lines: Line[]; off?: true | ((here: Here) => boolean) };
/** Whether a menu of the bar is greyed and shut where the person is. */
export const menuOff = ({ off }: Menu, here: Here): boolean => (typeof off === "function" ? off(here) : Boolean(off));

/** One of the toolbar's: a button, a list that opens under one, or a box written in. */
export type Tool =
  | "line"
  | { icon: ToolIcon; label: MessageKey; keys?: string; do: Do; on?: (here: Here) => boolean; off?: (here: Here) => boolean;
      /** The page answers its keys, where no menu line has them (Line.own). */
      own?: true;
      /** With a list too, a split button: the action, and beside it a narrow one opening the list, greyed alone where `listOff`. */
      lines?: Lines; listLabel?: MessageKey; listOff?: (here: Here) => boolean }
  | { icon: ToolIcon; label: MessageKey; lines: Lines; off?: (here: Here) => boolean }
  | { shown: (here: Here) => string; label: MessageKey; width: number; lines: Lines;
      /** What it shows is Leafen's own word (a zoom's "Fit"), so it is as wide as the word where a language has a longer one. */
      fits?: true;
      /** Its list is as wide as its words, as a zoom's. */
      fitted?: true;
      /** Each line drawn as what it names in the file, read as the list opens, by its label (a document's styles). */
      looks?: (doing: Doing) => Promise<Partial<Record<MessageKey, CSSProperties>>> }
  /** A word in place of a mark, its list opening under it, as Background, Layout, Theme and Transition; `icon`, a mark before it, as the theme builder's
     Colours. */
  | { word: MessageKey; label: MessageKey; width: number; icon?: ToolIcon; lines?: Lines; do?: Do; off?: (here: Here) => boolean }
  | { number: (here: Here) => number | null | undefined; label: MessageKey; set: (value: number) => Do; less: Do; more: Do;
      /** The keys the smaller and larger buttons say they answer. */
      lessKeys?: string; moreKeys?: string }
  /** What the bar tells and nothing does, as 'View only' for one who reads. */
  /** What the file is to the person, as the 'View only' pill; with `ask`, pressed it offers to ask for edit access. */
  | { told: MessageKey; ask?: Do }
  /** The lock of a locked file, for who may let go of it, in the pill's place (fileLock.tsx). */
  | { lock: ReactNode };

export type ToolIcon =
  | "undo" | "redo" | "print" | "spell" | "paint" | "bold" | "italic" | "underline" | "strike" | "textColour" | "highlight" | "fill"
  | "link" | "comment" | "image" | "left" | "center" | "right" | "justify" | "spacing" | "bullets" | "numbering" | "outdent" | "indent"
  | "clear" | "currency" | "percent" | "fewer" | "further" | "number" | "borders" | "merge" | "middle" | "wrap" | "rotate" | "chart"
  | "checklist" | "filter" | "sum" | "layout" | "theme" | "transition" | "add" | "select" | "textBox" | "shape" | "drawLine" | "stroke" | "weight" | "dash" | "more" | "search" | "zoomIn" | "fontAdd"
  | "rectangle" | "roundedRectangle" | "ellipse" | "editing" | "suggesting" | "viewing" | "hideMenus" | "showMenus" | "palette" | "share" | "web";

/** A line with no more to it than a command. */
export const runs = (label: MessageKey, command: string, params?: object, more: Partial<Exclude<Line, "line">> = {}): Line =>
  ({ label, do: (doing) => doing.run(command, params), ...more });
/** A line whose label is no word of the screens'. */
export const named = (text: string, command: string, params?: object, more: Partial<Exclude<Line, "line">> = {}): Line =>
  ({ label: "menu.item", text, do: (doing) => doing.run(command, params), ...more });
export const linesOf = (lines: Lines | undefined, here: Here): Line[] => (typeof lines === "function" ? lines(here) : lines ?? []);
export const under = (label: MessageKey, sub: Lines, more: Partial<Exclude<Line, "line">> = {}): Line => ({ label, sub, ...more });
