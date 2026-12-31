import { useEffect, type Dispatch, type RefObject, type SetStateAction } from "react";
import { fieldEscape } from "@/lib/fieldKeyBoundary";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import { copyEditorBlocks, writeEditorBlockClipboard } from "./blockClipboard";
import { selectedRootsInOrder } from "./blockSelectionKeyboard";
import { editorOwnsKeyboard, windowOpenOver } from "./editorScope";
import type { EditorSelection, NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/** Whether the keys are for something typed in or open, or for words chosen on the page, which the browser copies. A peek `root` is in is open too, and its editor's keys are not that. */
function keysTaken(root: Element | null) {
  const active = document.activeElement as HTMLElement | null;
  const over = active?.closest("input:not([type=checkbox]), textarea, select, [role=dialog], [role=alertdialog], [role=menu]");
  return Boolean(active?.isContentEditable || (over && !(root && over.contains(root)))) || document.getSelection()?.isCollapsed === false;
}

/**
 * A block chosen on a page its reader can't change — from its handle, or a
 * to-do by its box (heldControlPress.ts) — answers the two keys that change
 * nothing: ⌘C copies it as a block, and Escape lets go of it. The page's
 * other block keys take no part there (useBlockSelectionKeys).
 */
export function useReadPageBlockKeys({ adapter, rootRef, nested, rootBlockId, selectionRef, setSelection }: {
  adapter: NativeEditorGraphAdapter;
  rootRef: RefObject<HTMLDivElement | null>;
  nested: boolean;
  rootBlockId: string | null;
  selectionRef: RefObject<EditorSelection>;
  setSelection: Dispatch<SetStateAction<EditorSelection>>;
}) {
  useEffect(() => {
    if (!adapter.readOnly) return;
    const chosen = (event: Event) => {
      const current = selectionRef.current;
      if (!current?.size || event.defaultPrevented || !adapter.isCurrent() || !editorOwnsKeyboard(rootRef.current, nested)
        || windowOpenOver(rootRef.current) || keysTaken(rootRef.current)) return null;
      const ids = selectedRootsInOrder(adapter.graph, current, rootBlockId).map((block) => block.id);
      return ids.length ? ids : null;
    };
    const onKeyDown = (event: KeyboardEvent) => {
      const escape = fieldEscape(event) && !event.shiftKey;
      if (!escape && (chordLetter(event) !== "c" || !primaryModifier(event) || event.shiftKey || event.altKey)) return;
      const ids = chosen(event);
      if (!ids) return;
      // A page open over the page closes on Escape, its choice with it, as one that can be edited does.
      if (!escape || !rootRef.current?.closest('[data-row-page-mode="side"], [data-row-page-mode="center"], [data-page-peek]')) event.preventDefault();
      if (escape) setSelection(new Set());
      else void copyEditorBlocks(adapter, ids);
    };
    // The app's own "복사" sends no key.
    const onCopy = (event: ClipboardEvent) => {
      const ids = event.clipboardData && chosen(event);
      if (ids && writeEditorBlockClipboard(event.clipboardData!, adapter, ids)) event.preventDefault();
    };
    document.addEventListener("keydown", onKeyDown);
    document.addEventListener("copy", onCopy);
    return () => {
      document.removeEventListener("keydown", onKeyDown);
      document.removeEventListener("copy", onCopy);
    };
  }, [adapter, nested, rootBlockId, rootRef, selectionRef, setSelection]);
}
