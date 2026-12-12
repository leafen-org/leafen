import { matchesKeyboardShortcut, type KeyboardShortcutEventLike, type KeyboardShortcutId } from "@/lib/keyboardShortcuts";
import { shortcutBlockType, shortcutTextMark } from "./editorInputModel";

/**
 * What a block menu does with a block's keys — those its rows show and those
 * chosen blocks answer — which never reach the page behind it: from the
 * menu its handle's press opened they go to the blocks, the menu closing (⌘⇧P opens
 * the block's "옮기기", ⌘D duplicates, Delete and Backspace delete, ⌘⌥1
 * turns, ⌘⇧↓ moves down, ⌘⇧M comments; from its "전환" list too), while a
 * menu ⌘/, a right press or the selection toolbar's "⋯" opened keeps them,
 * nothing happening. With words in the search, Delete and Backspace edit them.
 */
const BLOCK_KEYS: readonly KeyboardShortcutId[] = ["moveBlock", "duplicateBlock", "duplicateBlockWithoutContent", "copyBlockLink",
  "addComment", "suggestEdits", "presentPage", "openInNewTab", "blockColor", "moveBlockUp", "moveBlockDown"];

/** Rows whose keys chosen blocks have none of their own for: the menu runs them. */
const ROW_KEYS_ONLY: Partial<Record<string, KeyboardShortcutId>> = {
  suggest: "suggestEdits", present: "presentPage", "open-tab": "openInNewTab",
};

/** Every row with a key, which a menu with no chosen blocks' keys — a reader's — runs. */
const ROW_KEYS: Partial<Record<string, KeyboardShortcutId>> = {
  ...ROW_KEYS_ONLY, "copy-link": "copyBlockLink", comment: "addComment", delete: "deleteBlock", duplicate: "duplicateBlock",
  "duplicate-empty": "duplicateBlockWithoutContent", move: "moveBlock",
};

export function isBlockMenuKey(event: KeyboardShortcutEventLike, searching: boolean) {
  if (matchesKeyboardShortcut("deleteBlock", event)) return !searching;
  return BLOCK_KEYS.some((id) => matchesKeyboardShortcut(id, event)) || shortcutBlockType(event) !== null || shortcutTextMark(event) !== null;
}

/** The row a block's key runs from its handle's menu, if the chosen blocks don't take it themselves. */
export function blockMenuKeyRow<Row extends { id: string; run(): void }>(event: KeyboardShortcutEventLike, rows: readonly Row[], blocks: boolean) {
  const keys = blocks ? ROW_KEYS_ONLY : ROW_KEYS;
  return rows.find((row) => {
    const id = keys[row.id];
    return id !== undefined && matchesKeyboardShortcut(id, event);
  });
}
