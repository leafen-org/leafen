// ⌘/ over one chosen row or card opens the page item menu, not its "⋯"
// menu: the view opens the row's menu through `openRowMenuByKey`, and the
// row menu reads `rowMenuOpenedByKey` while it opens (useRowContextMenu).
// Whether a menu opened from the row chooses it is asked here too
// (rowMenuChoosesRow), and whether a long press opens it at all
// (longPressKeptForWords). The lines that menu shows a key by do the same with
// it shut (rowMenuLineKey): the view asks for its row's menu as ⌘/ does
// (`doRowMenuLineByKey`), and the menu's opener does the line instead of
// opening (`rowMenuLineAsked`).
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

/** A line of the row menu its key does with the menu shut: "새 탭에서 열기", "댓글", "옮기기" and "이름 바꾸기". */
export type RowMenuLine = "new_tab" | "comment" | "move" | "rename";

let lineAsked: RowMenuLine | null = null;

/**
 * The line of the menu of the `chosen` rows or cards a key does, the menu
 * shut: ⌘⇧↵, ⌘⇧M, ⌘⇧P and ⌘⇧R, as ⌘/'s menu shows them — of several, whose
 * menu opens, comments on and names none of them, ⌘⇧P alone. The rows' own
 * keys — ⌘D, ⌘C, Delete — are the views' (useTableRowSelectionKeys,
 * useCardSelection).
 * A view with rows chosen asks this before the page around it or the item the
 * focus was left on hears the key: ⌘⇧P with a row chosen moved the page the
 * database is on, and ⌘⇧↵ after ↓ opened the card the choice had moved off.
 */
export function rowMenuLineKey(event: KeyboardShortcutEventLike, chosen: number): RowMenuLine | null {
  if (chosen > 0 && matchesKeyboardShortcut("movePage", event)) return "move";
  if (chosen !== 1) return null;
  return matchesKeyboardShortcut("openInNewTab", event) ? "new_tab"
    : matchesKeyboardShortcut("addComment", event) ? "comment"
      : matchesKeyboardShortcut("renamePage", event) ? "rename" : null;
}

/** Whether a key opens the card it is on in a new tab: Enter with the command key, Shift or none. */
export function newTabEnter(event: globalThis.KeyboardEvent) {
  return primaryModifier(event) && !event.altKey && fieldEnter(event);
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
