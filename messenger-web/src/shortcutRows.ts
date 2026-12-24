// The keyboard shortcuts pane's groups and rows (ShortcutsPane.tsx), in their
// order: what a key does, its keys, and what pressing its words does where they
// are a link. On a browser's page the keys a browser keeps for its own tabs
// (⌃Tab, ⌘1~9, ⌃Page Up/Down) aren't listed; in the Leafen app's window, where
// they work, they are.
import type { Word } from "./words";

export const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);
const COMMAND = MAC ? "⌘" : "Ctrl";
const OPTION = MAC ? "⌥" : "Alt";

/** What pressing a row's words does, where they are a link: a tab of the
 * rail by its name too (rail rows, ShortcutsPane.tsx). */
export type Run = "compose" | "browse" | "directory" | "jump" | "status" | "unreads";

/** A row: what it does; its keys — each a list of caps (one written "~,"
 * is words between them), more than one list read "a or b", or "a and b"
 * where it says so; words after the caps (a press of the pointer); where
 * it is shown alone (a Mac, the Leafen app's window); whether its ↑ alone does
 * it only where the reader chose so (환경설정 › 접근성), else going to the
 * messages. */
export type Row = { word: Word; keys: string[][]; run?: Run; and?: true; after?: Word; mac?: true; app?: true; up?: true };
export type Group = { word: Word; rows: Row[]; app?: true };

const arrows = (before: string[] = []) => [[...before, "←"], [...before, "→"], [...before, "↑"], [...before, "↓"]];

export const GROUPS: Group[] = [
  {
    word: "scBasics",
    rows: [
      { word: "newMessage", keys: [["Shift", COMMAND, "K"]], run: "compose" },
      { word: "scJump", keys: [[COMMAND, "K"]], run: "jump" },
      { word: "scEditLast", keys: [["↑"], [COMMAND, "↑"]], up: true },
      { word: "scUnsendLast", keys: [[COMMAND, "Z"]] },
      { word: "back", keys: [[COMMAND, "["], [COMMAND, "←"]] },
      { word: "forward", keys: [[COMMAND, "]"], [COMMAND, "→"]] },
      { word: "scCloseDialog", keys: [["Esc"]] },
      { word: "setStatus", keys: [["Shift", COMMAND, "Y"]], run: "status" },
    ],
  },
  { word: "scSidebar", rows: [{ word: "scResize", keys: [["←"], ["→"]] }] },
  {
    // The rail's tabs come first, by their place (ShortcutsPane.tsx).
    word: "scNavigation",
    rows: [
      { word: "scMoreMenu", keys: [["Ctrl", "0"]], mac: true },
      { word: "scAllUnreads", keys: [[COMMAND, "Shift", "A"]], run: "unreads" },
      { word: "scFocusMessages", keys: [["↑"], ["↓"]] },
      { word: "scNextSection", keys: MAC ? [[COMMAND, "F6"], ["Ctrl", COMMAND, "→"]] : [["F6"]] },
      { word: "scPreviousSection", keys: MAC ? [["Shift", COMMAND, "F6"], ["Ctrl", COMMAND, "←"]] : [["Shift", "F6"]] },
      { word: "scClick", keys: [["Enter"]] },
      { word: "scTextBigger", keys: [[COMMAND, "+"]] },
      { word: "scTextSmaller", keys: [[COMMAND, "-"]] },
      { word: "scScrollUp", keys: [["↑"], ["Page Up"]] },
      { word: "scScrollDown", keys: [["↓"], ["Page Down"]] },
      { word: "scPreviousDay", keys: [["Shift", "Page Up"]] },
      { word: "scNextDay", keys: [["Shift", "Page Down"]] },
      { word: "scRightPane", keys: [[COMMAND, "."]] },
      { word: "scBrowseChannels", keys: [["Shift", COMMAND, "L"]], run: "browse" },
      { word: "scDirectory", keys: [["Shift", COMMAND, "E"]] },
      { word: "scFullScreen", keys: [["Ctrl", COMMAND, "F"]], mac: true },
      { word: "scJumpUnread", keys: [[COMMAND, "J"]] },
    ],
  },
  {
    // Said by the screen reader (screenReaderKeys.ts).
    word: "scReaders",
    rows: [
      { word: "scPlayRecent", keys: [[COMMAND, OPTION, "~,", "0", "~-", "9"]] },
      { word: "scPlaySummary", keys: [[COMMAND, OPTION, "S"]] },
    ],
  },
  {
    word: "scMessaging",
    rows: [
      { word: "scSelectStart", keys: [["Shift", "↑"]] },
      { word: "scSelectEnd", keys: [["Shift", "↓"]] },
      { word: "scNewLine", keys: [["Shift", "Enter"], [OPTION, "Enter"]] },
      { word: "scReactLast", keys: [["Shift", COMMAND, "\\"]] },
      { word: "scMentionComplete", keys: [["@"]] },
      { word: "scChannelComplete", keys: [["#"]] },
      { word: "scEmojiComplete", keys: [[":"]] },
      { word: "scBold", keys: [[COMMAND, "B"]] },
      { word: "scItalic", keys: [[COMMAND, "I"]] },
      { word: "scUnderline", keys: [[COMMAND, "U"]] },
      { word: "scStrike", keys: [["Shift", COMMAND, "X"]] },
      { word: "scCode", keys: [["Shift", COMMAND, "C"]] },
      { word: "scBulleted", keys: [["Shift", COMMAND, "8"]] },
      { word: "scNumbered", keys: [["Shift", COMMAND, "7"]] },
      { word: "scQuote", keys: [["Shift", COMMAND, "9"]] },
      { word: "scCodeBlock", keys: [[OPTION, "Shift", COMMAND, "C"]] },
    ],
  },
  {
    word: "scReadGroup",
    rows: [
      { word: "scChannelRead", keys: [["Esc"]] },
      { word: "scAllRead", keys: [["Shift", "Esc"]] },
      { word: "scMarkUnread", keys: [[OPTION]], after: "scClickMessage" },
    ],
  },
  {
    word: "scConversations",
    rows: [
      { word: "scPrevious", keys: [[OPTION, "↑"]] },
      { word: "scNext", keys: [[OPTION, "↓"]] },
      { word: "scPreviousUnread", keys: [[OPTION, "Shift", "↑"]] },
      { word: "scNextUnread", keys: [[OPTION, "Shift", "↓"]] },
    ],
  },
  {
    word: "scAllUnreads",
    rows: [
      { word: "scExpandChannel", keys: [["→"]] },
      { word: "scCollapseChannel", keys: [["←"]] },
      { word: "scReadChannel", keys: [["Esc"]] },
      { word: "scPreviousChannel", keys: [["Shift", "Page Up"]] },
      { word: "scNextChannel", keys: [["Shift", "Page Down"]] },
    ],
  },
  {
    // The activity's (activityKeys.ts).
    word: "activity",
    rows: [
      { word: "scNextItem", keys: [["↓"]] },
      { word: "scPrevItem", keys: [["↑"]] },
      { word: "scOpenNext", keys: [[OPTION, "↓"]] },
      { word: "scOpenPrev", keys: [[OPTION, "↑"]] },
      { word: "scOpenNextUnread", keys: [["Shift", OPTION, "↓"]] },
      { word: "scOpenPrevUnread", keys: [["Shift", OPTION, "↑"]] },
      { word: "scOpenItem", keys: [["→"], ["Enter"]] },
      { word: "scBackToItem", keys: [["←"]] },
      { word: "scCloseItem", keys: [[COMMAND, "."], ["Esc"]] },
      { word: "scItemRead", keys: [["U"]] },
      { word: "scItemClear", keys: [["C"]] },
      { word: "scItemSave", keys: [["A"]] },
      { word: "scItemRemind", keys: [["M"]] },
      { word: "scItemSnooze", keys: [["S"]] },
      { word: "scItemForward", keys: [["F"]] },
      { word: "scItemPick", keys: [["X"]] },
      { word: "scPickSpace", keys: [["Space"]] },
      { word: "scPickedRead", keys: [[OPTION, "U"]] },
      { word: "scPickedClear", keys: [[OPTION, "C"]] },
    ],
  },
  {
    // A file put in the box written in (useShortcuts.ts).
    word: "scFilesGroup",
    rows: [{ word: "addFile", keys: [[COMMAND, "O"]] }, { word: "snippetMake", keys: [["Shift", COMMAND, "Enter"]] }],
  },
  {
    // A clip playing, or the file window's (mediaKeys.ts).
    word: "scMedia",
    rows: [
      { word: "scPlayPause", keys: [["Space"]] },
      { word: "scMuteUnmute", keys: [["M"]] },
      { word: "scSlower", keys: [["J"]] },
      { word: "scFaster", keys: [["L"]] },
      { word: "scNextFile", keys: [["→"]] },
      { word: "scPreviousFile", keys: [["←"]] },
    ],
  },
  {
    word: "scCanvasGroup",
    rows: [
      { word: "scCanvasTalks", keys: [[COMMAND, OPTION, "T"]] },
      { word: "scCanvasReactions", keys: [[COMMAND, OPTION, "E"]] },
      { word: "scContextMenu", keys: [["Ctrl", "Enter"]] },
      { word: "scReaderView", keys: [[COMMAND, OPTION, "R"]] },
      { word: "scFind", keys: [[COMMAND, "F"]] },
      { word: "scFindPrevious", keys: [[COMMAND, "Shift", "F"]] },
      { word: "scInsertLink", keys: [[COMMAND, "Shift", "U"]] },
      { word: "scAnchorLink", keys: [["Ctrl", OPTION, "Q"]] },
      { word: "scUndo", keys: [[COMMAND, "Z"]] },
      { word: "scRedo", keys: [[COMMAND, "Shift", "Z"]] },
      { word: "scItemUp", keys: [["Ctrl", "Shift", "↑"]] },
      { word: "scItemDown", keys: [["Ctrl", "Shift", "↓"]] },
      { word: "scCanvasBold", keys: [[COMMAND, "B"]] },
      { word: "scCanvasItalic", keys: [[COMMAND, "I"]] },
      { word: "scCanvasUnderline", keys: [[COMMAND, "U"]] },
      { word: "scCanvasStrike", keys: [[COMMAND, "Shift", "X"]] },
      { word: "scInlineCode", keys: [[COMMAND, "Shift", "C"]] },
      { word: "scParagraphStyle", keys: [[COMMAND, OPTION, "0"]] },
      { word: "scBigHeading", keys: [[COMMAND, OPTION, "1"]] },
      { word: "scMediumHeading", keys: [[COMMAND, OPTION, "2"]] },
      { word: "scSmallHeading", keys: [[COMMAND, OPTION, "3"]] },
      { word: "scQuoteStyle", keys: [[COMMAND, "Shift", ">"]] },
      { word: "scCodeBlockStyle", keys: [[COMMAND, OPTION, "Shift", "C"]] },
      { word: "scChecklistStyle", keys: [[COMMAND, "Shift", "9"]] },
      { word: "scBulletedStyle", keys: [[COMMAND, "Shift", "8"]] },
      { word: "scNumberedStyle", keys: [[COMMAND, "Shift", "7"]] },
      { word: "scToggleStyles", keys: [["Ctrl", "`"]] },
      { word: "scInsertFile", keys: [[COMMAND, "O"]] },
      { word: "scCardView", keys: [[COMMAND, "Enter"]] },
      { word: "scPrintCanvas", keys: [[COMMAND, "P"]] },
    ],
  },
  {
    word: "scListsGroup",
    rows: [
      { word: "scCellsMove", keys: arrows() },
      { word: "scCellsMore", keys: arrows(["Shift"]) },
      { word: "scFirstCell", keys: [["Home"]] },
      { word: "scLastCell", keys: [["End"]] },
      { word: "scPageMove", keys: [["Page Up"], ["Page Down"]] },
      { word: "scSelectFirst", keys: [[COMMAND, "Shift", "↑"]] },
      { word: "scSelectLast", keys: [[COMMAND, "Shift", "↓"]] },
      { word: "scEditCell", keys: [["Enter"], ["F2"]] },
      { word: "scOpenListItem", keys: [[OPTION, "Enter"]] },
      { word: "scAddItemBelow", keys: [["Shift", "Enter"]] },
      { word: "scClearCells", keys: [["Delete"]] },
      { word: "scUndo", keys: [[COMMAND, "Z"]] },
      { word: "scRedo", keys: [[COMMAND, "Shift", "Z"]] },
      { word: "scContextMenu", keys: [["Shift", "F10"]] },
    ],
  },
  {
    // The workspaces (useShortcuts.ts); a browser keeps ⌃Tab and ⌘1~9 for its tabs.
    word: "scWorkspaces",
    rows: [
      { word: "scNextWorkspace", keys: [["Ctrl", "Tab"]], app: true },
      { word: "scPreviousWorkspace", keys: [["Ctrl", "Shift", "Tab"]], app: true },
      { word: "scSomeWorkspace", keys: [[COMMAND], ["1-9"]], and: true, app: true },
      { word: "scWorkspaceSwitcher", keys: [[COMMAND, "Shift", "S"]] },
    ],
  },
  {
    word: "scTabs",
    app: true,
    rows: [
      { word: "scNextTab", keys: [["Ctrl", "Page Down"]] },
      { word: "scPreviousTab", keys: [["Ctrl", "Page Up"]] },
    ],
  },
  {
    word: "scFocused",
    rows: [
      { word: "scEditMine", keys: [["E"]] },
      { word: "scDeleteMine", keys: [["Delete"]] },
      { word: "scReact", keys: [["R"]] },
      { word: "scOpenThread", keys: [["→"], ["T"]] },
      { word: "scPin", keys: [["P"]] },
      { word: "scForwardMessage", keys: [["F"]] },
      { word: "scTodo", keys: [["A"]] },
      { word: "scSave", keys: [[COMMAND, "Shift", "S"]] },
      { word: "scUnreadFromHere", keys: [["U"]] },
      { word: "scRemindMessage", keys: [["M"]] },
      { word: "scAddToList", keys: [["V"]] },
      { word: "scCopyLink", keys: [["L"]] },
      { word: "scCopyText", keys: [[COMMAND, "C"]] },
    ],
  },
  { word: "scSections", rows: [{ word: "scFoldAll", keys: [[OPTION]], after: "scClickSection" }] },
  {
    // A huddle's (huddle/place.ts), from anywhere.
    word: "scHuddles",
    rows: [
      { word: "scHuddleToggle", keys: [[COMMAND, OPTION, "Shift", "H"]] },
      { word: "scHuddleMute", keys: [["Shift", COMMAND, "Space"]] },
    ],
  },
];
