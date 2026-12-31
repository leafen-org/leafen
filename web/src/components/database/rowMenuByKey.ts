// ⌘/ over one chosen row or card opens the page item menu, not its "⋯"
// menu: the view opens the row's menu through `openRowMenuByKey`, and the
// row menu reads `rowMenuOpenedByKey` while it opens (useRowContextMenu).
// Whether a menu opened from the row chooses it is asked here too
// (rowMenuChoosesRow), and whether a long press opens it at all
// (longPressKeptForWords). The lines that menu shows a key by do the same with
// it shut (rowMenuLineKey): the view asks for its row's menu as ⌘/ does
// (`doRowMenuLineByKey`), and the menu's opener does the line instead of
// opening (`rowMenuLineAsked`). ⌘↵, which no line of it shows, opens the row
// the same way (`opensByKey`). With the menu open they do its lines too, the
// views' ⌘D and Delete with them (openRowMenuKey, which the menu asks).
import type { MouseEvent } from "react";
import { keepRightPress } from "@/lib/desktopTextMenu";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { type KeyboardShortcutEventLike, matchesKeyboardShortcut, primaryModifier } from "@/lib/keyboardShortcuts";
import { phoneScreen } from "@/lib/screenKind";

let openingByKey = false;

/** Opens a row's or card's menu as ⌘/ over it alone does. */
export function openRowMenuByKey(open: () => void) {
  openingByKey = true;
  try {
    open();
  } finally {
    openingByKey = false;
  }
}

/** Whether the row menu opening now is ⌘/'s over one chosen row or card. */
export function rowMenuOpenedByKey() {
  return openingByKey;
}

/** A line of the row menu its key does with the menu shut: "새 탭에서 열기", "댓글", "옮기기" and "이름 바꾸기"; "open" by ⌘↵, as the view opens its pages. */
export type RowMenuLine = "open" | "new_tab" | "comment" | "move" | "rename";

let lineAsked: RowMenuLine | null = null;

/**
 * The line of the menu of the `chosen` rows or cards a key does, the menu
 * shut: ⌘⇧↵, ⌘⇧M, ⌘⇧P and ⌘⇧R, as ⌘/'s menu shows them — of several, whose
 * menu opens, comments on and names none of them, ⌘⇧P alone — and ⌘↵, which
 * opens the first of them as their view shows them. The rows' own
 * keys — ⌘D, ⌘C, Delete — are the views' (useTableRowSelectionKeys,
 * useCardSelection).
 * A view with rows chosen asks this before the page around it or the item the
 * focus was left on hears the key: ⌘⇧P with a row chosen moved the page the
 * database is on, and ⌘⇧↵ after ↓ opened the card the choice had moved off.
 */
export function rowMenuLineKey(event: Parameters<typeof opensByKey>[0], chosen: number): RowMenuLine | null {
  if (chosen > 0 && opensByKey(event)) return "open";
  if (chosen > 0 && matchesKeyboardShortcut("movePage", event)) return "move";
  if (chosen !== 1) return null;
  return matchesKeyboardShortcut("openInNewTab", event) ? "new_tab"
    : matchesKeyboardShortcut("addComment", event) ? "comment"
      : matchesKeyboardShortcut("renamePage", event) ? "rename" : null;
}

/** A line of a row's menu a key does while the menu is open: those of rowMenuLineKey, and those it shows by keys the views or the page hear with it shut. */
export type OpenRowMenuLine = Exclude<RowMenuLine, "open"> | "duplicate" | "trash" | "suggest" | "present";

/**
 * The line a key does with a row's menu open, by the keys its lines show:
 * ⌘⇧P, ⌘⇧M, ⌘⇧↵, ⌘⇧R, ⌘⇧⌥X, ⌘⌥P, ⌘D and Delete. Words in its search keep
 * ⌘D and Delete, and Backspace held down until they are gone goes no further.
 */
export function openRowMenuKey(event: KeyboardEvent): OpenRowMenuLine | null {
  const line = rowMenuLineKey(event, 1), field = event.target;
  if (line) return line === "open" ? null : line;
  if (matchesKeyboardShortcut("suggestEdits", event)) return "suggest";
  if (matchesKeyboardShortcut("presentPage", event)) return "present";
  if (field instanceof HTMLInputElement && field.value !== "") return null;
  return matchesKeyboardShortcut("duplicateBlock", event) ? "duplicate" : matchesKeyboardShortcut("deleteBlock", event) && !event.repeat ? "trash" : null;
}

/**
 * Whether a key opens what is chosen — a row, a card, a table's cell by its
 * row — as its view opens its pages: ⌘↵. With Shift it is "새 탭에서 열기".
 */
export function opensByKey(event: KeyboardShortcutEventLike & Parameters<typeof fieldEnter>[0]) {
  return primaryModifier(event) && !event.shiftKey && !event.altKey && fieldEnter(event);
}

/** How a key on a table's chosen cell opens its row: ⌘↵ as its view opens its pages, ⌘⇧↵ on its title in a new tab; null, it opens none. */
export function cellOpensRow(event: Parameters<typeof opensByKey>[0], title: boolean): "default" | "new_tab" | null {
  return opensByKey(event) ? "default" : title && matchesKeyboardShortcut("openInNewTab", event) ? "new_tab" : null;
}

/** Whether a key is ⌘↵ in the words being written in a table's `cell`, where it does nothing: it neither leaves them, as Enter does, nor opens their row. */
export function opensNoneWhileWritten(cell: HTMLElement, event: Parameters<typeof opensByKey>[0] & { target: EventTarget | null }) {
  return opensByKey(event) && event.target instanceof HTMLElement && event.target !== cell && event.target.isContentEditable && cell.contains(event.target);
}

/** Does one line of a row's or card's menu, asked for through what opens that menu. */
export function doRowMenuLineByKey(line: RowMenuLine, open: () => void) {
  lineAsked = line;
  try {
    openRowMenuByKey(open);
  } finally {
    lineAsked = null;
  }
}

/** The line to do instead of opening the row menu now asked for, if a key asked for one. */
export function rowMenuLineAsked() {
  return lineAsked;
}

/**
 * Whether a row's menu opened from the row itself — a right press, a long
 * press — chooses that row, the one rule every view asks (TableView,
 * cardSelection's menuChoose). On a pointer's screen it does, list and gallery
 * leave it chosen. On a phone it does not: its menu is the "작업" sheet
 * (DatabaseRowPhoneSheet) and the row is chosen neither while it is open nor
 * once it closes, as table and list rows long pressed.
 */
export function rowMenuChoosesRow() {
  return !phoneScreen();
}

// The field being written as a finger's press went down: Android Chrome gives a long press's field
// the focus before its menu event, the press let go, so the field is read as the press began. A
// key since ends the press: the menu key's event is the row's.
let writing: HTMLElement | null = null;
if (typeof document !== "undefined") {
  document.addEventListener("pointerdown", (event) => {
    const field = document.activeElement;
    writing = event.pointerType === "touch" && field instanceof HTMLElement && (field.isContentEditable || field.matches("input, textarea")) ? field : null;
  }, true);
  document.addEventListener("keydown", () => { writing = null; }, true);
}

/**
 * Whether a finger's long press fell on a value being written as it began — in
 * its field, or in the box a table's cell writes it in ([data-cell-editor]) —
 * where it chooses the word under it with the system's own menu and opens no
 * row menu, nor the block's around it. Such a
 * press is kept from the menus around it here (keepRightPress), its default
 * left to the browser. Every view's row menu from a press asks it first
 * (useRowContextMenu, TableView).
 */
export function longPressKeptForWords(event: MouseEvent<HTMLElement>) {
  const field = writing, target = event.target;
  if (!field?.isConnected || !(target instanceof Node)) return false;
  const box = (target instanceof Element ? target : target.parentElement)?.closest("[data-cell-editor]");
  if (!field.contains(target) && !box?.contains(field)) return false;
  keepRightPress(event);
  return true;
}

/**
 * Before a press on a row's name opens its menu: what was being written in it
 * is left, so no name is written behind the menu, nor again once it closes.
 * False where a finger's long press on those words keeps them (longPressKeptForWords).
 */
export function menuPressLeavesWords(event: MouseEvent<HTMLElement>) {
  const writing = document.activeElement;
  if (!(writing instanceof HTMLElement) || !event.currentTarget.contains(writing)) return true;
  if (longPressKeptForWords(event)) return false;
  writing.blur();
  return true;
}
