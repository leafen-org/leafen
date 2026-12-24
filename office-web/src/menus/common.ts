// The menus the three editors share: what is done to the file itself, to
// what is picked in it, and where help is.
import { canKeep } from "@leafen/shared-web/offlineKept";
import { t, type MessageKey } from "../i18n";
import { myFonts } from "./fontLibrary";
import { onMac } from "./keys";
import { runs, under, type Do, type Here, type Line, type Menu } from "./types";

/**
 * File › Make available offline, ticked once asked for. Where this device keeps no files yet it asks first, and
 * leads to the drive's settings that turn that on — or says that it can't be on here; off where the file may not be
 * kept.
 */
export const offlineLine: Line = {
  label: "menu.offline",
  do: (doing) => (doing.page.offline?.ready ? doing.page.offline.turn() : doing.ask(canKeep() ? {
    title: "offline.needed", says: "offline.neededWhat", cancel: true, press: "offline.openSettings", fields: [],
    then: () => void window.open("/drive/settings", "_blank", "noopener"),
  } : { title: "status.notHere", says: "offline.notPossible", press: "ask.ok", fields: [], then: () => undefined })),
  off: (_, page) => !page.offline, on: (_, page) => Boolean(page.offline?.ready && page.offline.on),
};

/** File › Approvals, Labels and Security limitations: the drive's panes for the file. */
export const approvalsLine: Line = { label: "menu.approvals", do: ({ page }) => page.pane("approvals") };
export const labelsLine: Line = { label: "menu.labels", do: ({ page }) => page.pane("labels") };
export const restrictionsLine: Line = { label: "menu.restrictions", do: ({ page }) => page.pane("restrictions") };

export function fileMenu({ blank, formats, setup, ruled, reuse, language, more, imports, settings, copy, preview }: {
  blank: MessageKey;
  /** New's lines after the blank file's, under a line. */
  more?: Line[];
  /** After Open. */
  imports?: Line;
  /** After the file's language, before Page setup. */
  settings?: Line;
  formats: Line[];
  /** Page setup, where the kind has it in this menu: a spreadsheet's is in its print settings. */
  setup?: Line;
  /** A rule before Page setup and Print, as a spreadsheet's and a presentation's have, and not a document's. */
  ruled?: true;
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
      ...(ruled ? ["line" as const] : []),
      ...(setup ? [setup] : []),
      ...(preview ? [preview] : []),
      { label: "menu.print", do: ({ asPdf }) => asPdf("print"), keys: "Mod+P", own: true },
    ],
  };
}

/**
 * Tools › Voice typing, its line and keys: the computer's own dictation types into the file, as
 * into any page (the user's choice, 2026-12-15), and the line says how to start it.
 */
export const voiceLine = (label: MessageKey): Line => ({
  label, keys: "Mod+Shift+S", own: true,
  do: (doing) => doing.ask({ title: label, fields: [], press: "ask.done", then: () => undefined, told: [["voice.mac", t("voice.macHow")], ["voice.windows", t("voice.windowsHow")]] }),
});

/** Tools' last line, after a rule: the file's activity dashboard. One who may not edit the file keeps their own setting in it. */
export const dashboardLine: Line = { label: "editor.dashboard", do: ({ page }) => page.activity() };

/** Tools › Check accessibility: what the engine finds, said beside the file (AccessPanel.tsx). */
export const accessChecks: Line = { label: "tools.accessibility", do: ({ chips }) => chips?.panel("accessibility") };

/** Insert › Emoji: the window they are found and picked in, by what is written (EmojiWindow.tsx). */
export const emojiLine: Line = { label: "insert.emoji", do: (doing) => doing.emoji?.() };

/** Find and replace's keys: ⌘⇧H on a Mac, where ⌘H hides the browser, else Ctrl+H. */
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
 * Help: Search the menus, the kind's help, Training and Updates, the line to help improve it, a spreadsheet's
 * Function list, and Keyboard shortcuts — Leafen's guide, its releases' notes and its issues.
 */
export const helpMenuOf = (help: MessageKey, more: Line[] = []): Menu => ({
  label: "menu.help",
  // The first line finds any line of the menus; here the engine's own commands too (MenuSearch.tsx).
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

/** The zoom list's sizes; given the size in force (`at`, in percent), its line lit. */
export const zoomLines = (command: string, param: string, values: number[], at?: (here: Here) => number | undefined): Line[] =>
  values.map((value) => ({ label: "menu.item", text: `${value}%`, do: (doing) => doing.run(command, { [param]: value }),
    ...(at ? { lit: (here: Here) => !here.view.fit && at(here) === value } : {}) }));

export const sizes = [8, 9, 10, 11, 12, 14, 16, 18, 20, 24, 28, 32, 36, 48, 60, 72, 96];

/** The fonts offered: those Office files are written in, most of them, and the ones the engines draw with. */
const fonts = [
  "맑은 고딕", "바탕", "돋움", "굴림", "궁서", "Noto Sans KR", "Arial", "Calibri", "Cambria", "Courier New", "Georgia", "Helvetica",
  "Inter", "Tahoma", "Times New Roman", "Trebuchet MS", "Verdana",
];

/** The fonts last put, the latest first: five, whatever the file. */
const recentAt = "leafen:office:recentFonts";
const recentMost = 5;
const recentFonts = (): string[] => {
  try {
    const kept = JSON.parse(window.localStorage.getItem(recentAt) ?? "[]") as unknown;
    return Array.isArray(kept) ? kept.filter((name): name is string => typeof name === "string").slice(0, recentMost) : [];
  } catch {
    return [];
  }
};
/** The heading over them: 11 bold on a line of 32, 12 from the list's edge. */
const recentHeading = { padding: "6px 12px", color: "var(--text)", fontSize: 11, fontWeight: 500, lineHeight: "20px" };
const keepRecent = (name: string) => {
  try {
    window.localStorage.setItem(recentAt, JSON.stringify([name, ...recentFonts().filter((one) => one !== name)].slice(0, recentMost)));
  } catch {
    // A browser that keeps nothing lists none.
  }
};

/** The fonts offered, an editor's own (`more`) and the person's among them, by name. */
export const fontsOffered = (more: string[] = []): string[] => [...new Set([...fonts, ...more, ...myFonts()])].sort((one, other) => one.localeCompare(other));
/**
 * The toolbar's font list: More fonts, the fonts last put under a heading, then those offered — with an editor's own,
 * `more` — and the person's own (My fonts) by name; each named in its own face, the one the text is in ticked and lit.
 */
export const fontLines = (line: (name: string) => Line, more: string[] = []) => (): Line[] => {
  const drawn = (name: string): Line => {
    const one = line(name);
    if (one === "line") return one;
    const put = one.do;
    return { ...one, look: { fontFamily: `"${name}", system-ui, sans-serif` }, lit: (here) => here.font === name, do: put && ((doing) => (keepRecent(name), put(doing))) };
  };
  const recent = recentFonts();
  return [
    { label: "fonts.more", mark: "fontAdd", do: ({ page }) => page.fonts() },
    "line",
    ...(recent.length ? [{ label: "fonts.recent", heading: true, look: recentHeading } as Line, ...recent.map(drawn), "line" as const] : []),
    ...fontsOffered(more).map(drawn),
  ];
};
