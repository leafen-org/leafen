// The menus the three editors share: what is done to the file itself, to
// what is picked in it, and where help is.
import { t, type MessageKey } from "../i18n";
import { myFonts } from "./fontLibrary";
import { onMac } from "./keys";
import { runs, under, type Do, type Line, type Menu } from "./types";

/**
 * File › Make available offline, ticked once asked for. Where this device keeps no files yet it asks first, as the
 * original asks for its extension, and leads to the drive's settings that turn that on; off where the file may not be kept.
 */
export const offlineLine: Line = {
  label: "menu.offline",
  do: (doing) => (doing.page.offline?.ready ? doing.page.offline.turn() : doing.ask({
    title: "offline.needed", says: "offline.neededWhat", cancel: true, press: "offline.openSettings", fields: [],
    then: () => void window.open("/drive/settings", "_blank", "noopener"),
  })),
  off: (_, page) => !page.offline, on: (_, page) => Boolean(page.offline?.ready && page.offline.on),
};

/** File › Approvals, Labels and Security limitations: the drive's panes for the file. */
export const approvalsLine: Line = { label: "menu.approvals", do: ({ page }) => page.pane("approvals") };
export const labelsLine: Line = { label: "menu.labels", do: ({ page }) => page.pane("labels") };
export const restrictionsLine: Line = { label: "menu.restrictions", do: ({ page }) => page.pane("restrictions") };

export function fileMenu({ blank, formats, setup, reuse, language, more, imports, settings, copy, preview }: {
  blank: MessageKey;
  /** New's lines after the blank file's, under a line. */
  more?: Line[];
  /** After Open. */
  imports?: Line;
  /** After the file's language, before Page setup. */
  settings?: Line;
  formats: Line[];
  setup: Line;
  /** Between Open and Make a copy. */
  reuse?: Line;
  /** Make a copy where it has lines under it, as a presentation's. */
  copy?: Line;
  /** Between Page setup and Print, as a presentation's Print preview. */
  preview?: Line;
  /** The file's language, before Page setup. */
  language?: Line;
}): Menu {
  return {
    label: "menu.file",
    lines: [
      under("menu.new", [
        { label: blank, do: ({ page }) => page.newFile() },
        ...(more ? ["line" as const, ...more] : []),
        { label: "menu.fromGallery", do: ({ page }) => page.gallery() },
      ]),
      { label: "menu.open", do: ({ page }) => page.open(), keys: "Mod+O", own: true },
      ...(imports ? [imports] : []),
      ...(reuse ? [reuse] : []),
      copy ?? { label: "menu.makeCopy", do: ({ page }) => page.copy() },
      "line",
      under("menu.share", [
        { label: "menu.shareWithOthers", mark: "share", do: ({ page }) => page.share() },
        { label: "publish.title", mark: "web", do: ({ page }) => page.publish?.(), off: (_, page) => !page.publish },
      ]),
      under("menu.download", formats),
      approvalsLine,
      "line",
      labelsLine,
      { label: "menu.rename", do: ({ page }) => page.rename?.(), off: (_, page) => !page.rename },
      { label: "menu.move", do: ({ page }) => page.move?.(), off: (_, page) => !page.move },
      { label: "menu.shortcut", do: ({ page }) => page.shortcut() },
      { label: "menu.trash", do: ({ page }) => page.trash?.(), off: (_, page) => !page.trash },
      "line",
      under("menu.versions", [
        { label: "menu.nameVersion", do: ({ page }) => page.nameVersion() },
        { label: "menu.seeVersions", do: ({ page }) => page.versions(), keys: "Mod+Alt+Shift+H", own: true },
      ]),
      offlineLine,
      "line",
      { label: "menu.details", do: ({ page }) => page.details() },
      restrictionsLine,
      ...(language ? [language] : []),
      ...(settings ? [settings] : []),
      setup,
      ...(preview ? [preview] : []),
      { label: "menu.print", do: ({ asPdf }) => asPdf("print"), keys: "Mod+P", own: true },
    ],
  };
}

/**
 * Tools › Voice typing, as the original's line and keys: the computer's own
 * dictation types into the file, as into any page (the user's choice,
 * 2026-12-15), and the line says how to start it.
 */
export const voiceLine = (label: MessageKey): Line => ({
  label, keys: "Mod+Shift+S", own: true,
  do: (doing) => doing.ask({ title: label, fields: [], press: "ask.done", then: () => undefined, told: [["voice.mac", t("voice.macHow")], ["voice.windows", t("voice.windowsHow")]] }),
});

/** Insert › Emoji: the faces and marks most used, each put in as the editor puts in text. */
export const emojiLine = (put: (text: string) => Do): Line => ({
  label: "menu.item",
  symbols: {
    chars: [..."😀😃😄😁😆😅😂🤣😊😇🙂😉😍🥰😘😋😎🤔🤗😐😏😮😢😭😡👍👎👏🙌🙏💪👀🎉🎊🎁❤💙💚💛🔥⭐✨✅❌⚠❓❗💡📌📎📅📝📊🚀🏠☀☕🍀"].map((char) => [char, char]),
    pick: put,
  },
});

/** Tools' last line, as the original's: the file's activity dashboard. */
export const dashboardLine: Line = { label: "editor.dashboard", do: ({ page }) => page.activity() };

/** Find and replace's keys, as the original's: ⌘⇧H on a Mac, where ⌘H hides the browser, else Ctrl+H. */
export const findKeys = onMac ? "Mod+Shift+H" : "Ctrl+H";

/** Undo to Select all, which each editor's Edit menu starts with. */
export const editLines = (remove: string): Line[] => [
  runs("menu.undo", "edit.undo", undefined, { keys: "Mod+Z" }),
  runs("menu.redo", "edit.redo", undefined, { keys: "Mod+Y" }),
  "line",
  { label: "menu.cut", do: ({ copied }) => copied(true), keys: "Mod+X", off: (here) => Boolean(here.nothing) },
  { label: "menu.copy", do: ({ copied }) => copied(false), keys: "Mod+C", off: (here) => Boolean(here.nothing) },
  { label: "menu.paste", do: ({ paste }) => paste(false), keys: "Mod+V" },
  { label: "menu.pastePlain", do: ({ paste }) => paste(true), keys: "Mod+Shift+V", own: true },
  "line",
  runs("menu.selectAll", remove === "text.delete" ? "select.all" : "edit.selectAll", undefined, { keys: "Mod+A" }),
  runs("menu.delete", remove, undefined, { off: (here) => Boolean(here.nothing) }),
];

/** Where Help's lines lead: the guide's chapter on these files, the releases' notes, and the project's issues to say what would help. */
const guided = (address: string): Do => () => void window.open(address, "_blank", "noopener");
const guide = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md";
const releases = "https://github.com/leafen-org/leafen/releases";
const feedback = "https://github.com/leafen-org/leafen/issues/new/choose";

/**
 * Help, as the original's: Search the menus, the kind's help, Training and Updates, the line to help improve it, a
 * spreadsheet's Function list, and Keyboard shortcuts — Leafen's guide, its releases' notes and its issues in
 * place of Google's pages.
 */
export const helpMenuOf = (help: MessageKey, more: Line[] = []): Menu => ({
  label: "menu.help",
  // The original's first line finds any line of the menus; here the engine's own commands too (MenuSearch.tsx).
  lines: [
    { label: "menu.searchMenus", do: ({ search }) => search(), keys: "Alt+/", own: true },
    "line",
    { label: help, do: guided(guide) },
    { label: "help.training", do: guided(`${guide}#the-editor`) },
    { label: "help.updates", do: guided(releases) },
    "line",
    { label: "help.improve", do: guided(feedback) },
    "line",
    ...more,
    { label: "menu.shortcuts", do: ({ page }) => page.keys(), keys: "Mod+/", own: true },
  ],
});

/** Help with only Search the menus and Keyboard shortcuts, as a file only read has it here (reading.tsx). */
export const helpMenu: Menu = {
  label: "menu.help",
  lines: [
    { label: "menu.searchMenus", do: ({ search }) => search(), keys: "Alt+/", own: true },
    "line",
    { label: "menu.shortcuts", do: ({ page }) => page.keys(), keys: "Mod+/", own: true },
  ],
};

export const zoomLines = (command: string, param: string, values: number[]): Line[] =>
  values.map((value) => ({ label: "menu.item", text: `${value}%`, do: (doing) => doing.run(command, { [param]: value }) }));

export const sizes = [8, 9, 10, 11, 12, 14, 16, 18, 20, 24, 28, 32, 36, 48, 60, 72, 96];

/** The fonts offered: those Office files are written in, most of them, and the ones the engines draw with. */
const fonts = [
  "맑은 고딕", "바탕", "돋움", "굴림", "궁서", "Noto Sans KR", "Arial", "Calibri", "Cambria", "Courier New", "Georgia", "Helvetica",
  "Inter", "Tahoma", "Times New Roman", "Trebuchet MS", "Verdana",
];

/** The toolbar's font list, as the original's: More fonts, then those offered — with an editor's own, `more` — and the person's own (My fonts) by name. */
export const fontLines = (line: (name: string) => Line, more: string[] = []) => (): Line[] => [
  { label: "fonts.more", do: ({ page }) => page.fonts() },
  "line",
  ...[...new Set([...fonts, ...more, ...myFonts()])].sort((one, other) => one.localeCompare(other)).map(line),
];
