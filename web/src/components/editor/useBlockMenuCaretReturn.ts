import { useEffect, useLayoutEffect, useRef, type MutableRefObject } from "react";
import type { Editor } from "@tiptap/core";
import { closedForFault } from "../../../../shared-web/src/boxApart";
import { focusEditable, focusTitleStartInPlace, getEditable } from "./focus";
import { useNativeTiptapUi } from "./nativeTiptapReactContext";

/**
 * How long the ⌘/ menu put away leaves the caret nowhere before it comes to
 * the page's title: a letter typed right after Escape or a press beside the
 * menu, or 0.2 s after it, goes nowhere, and one typed 0.3 s after it or
 * later goes in before the title's first letter.
 */
const TITLE_CARET_AFTER_MS = 250;

// A row that did its work and left the ⌘/ menu open (a code block's "코드 줄바꿈" chosen by the keys).
let rowActedOpen = false;
/** Marks the open menu as used: put away then, it gives the caret back where it was, as a row closing it does. */
export function blockMenuRowActedOpen() {
  rowActedOpen = true;
}

/**
 * Where the caret goes when a menu a key opened from a line (⌘/, the color
 * and turn shortcuts) closes with nothing chosen meanwhile: back in the line,
 * or, when the ⌘/ menu was put away — Escape on it, or a press beside it,
 * which it takes for itself — at the start of the page's title, the page
 * staying where it is (focusTitleStartInPlace), a moment later
 * (TITLE_CARET_AFTER_MS): after Escape, a press on the page beside the menu
 * or a press on the title's row beside its words (on a long page from a line
 * far down too, the page not moving until the letter), a letter typed a
 * moment after goes in before the title's first letter. Opened by the
 * handle or with its block chosen (the selection toolbar's "⋯"), the menu
 * holds no caret and gives none back: the block stays chosen and a letter
 * typed goes nowhere. Escape on the color and turn menus keeps the line.
 * A code block's ⌘/ menu put away gives the caret to the start of its code
 * instead, the same moment later; and one whose row did its work with the
 * menu left open (its wrap switched by the keys) gives it back where it was.
 *
 * It returns what the menu's own putting away (its Escape and outside press)
 * calls; the menu's rows close it themselves.
 */
export function useBlockMenuCaretReturn({ editor, pageId, block, open, caretHeld, mainMenu, close }: {
  editor: Editor | undefined;
  pageId: string;
  /** The block the menu is for: a code block's code takes the caret its Escape gives back. */
  block?: { id: string; type: string };
  open: boolean;
  /** Set when a key opened the menu from text with the caret in it; read and cleared as it closes. */
  caretHeld: MutableRefObject<boolean>;
  /** The menu opened on its main panel (⌘/), not on colors or "전환". */
  mainMenu: boolean;
  /** Closes the menu. */
  close(): void;
}) {
  const codeBlockId = block?.type === "code" ? block.id : undefined;
  const anyChosen = useNativeTiptapUi(state => state.selection.size > 0, false);
  const chosenNow = useRef(anyChosen);
  chosenNow.current = anyChosen;
  const latest = useRef({ mainMenu, close });
  latest.current = { mainMenu, close };
  // Put away by its Escape or a press beside it, not closed by a row.
  const dismissed = useRef(false);
  // The caret on its way to the title, given up by a press or another menu meanwhile.
  const toTitleLater = useRef<(() => void) | undefined>(undefined);
  useEffect(() => () => toTitleLater.current?.(), []);
  // Only a menu that was drawn open closes: a handle a key woke (BlockHandleGate)
  // opens its menu in the same pass it comes up in, before this first runs with
  // the closed state it was first drawn with, which took the held caret back to
  // the line a frame later, under the open menu (2026-11-18: ⌘/ or the
  // selection toolbar's "⋯" left the keys in the text, the next letter over
  // the chosen words and Escape lost on the menu).
  const wasOpen = useRef(false);
  // As it closes, after the menu's layer has let the focus go and before that
  // layer would give it back to the line it was opened from (overlayLayer's
  // restore, in a microtask after): the title takes it, so the layer leaves it
  // be, and lets it go in the next microtask, keys going nowhere until the
  // caret comes.
  useLayoutEffect(() => {
    const closed = wasOpen.current && !open;
    wasOpen.current = open;
    const acted = rowActedOpen;
    if (closed || open) rowActedOpen = false;
    const toTitle = dismissed.current && latest.current.mainMenu && !acted;
    if (closed || open) dismissed.current = false;
    if (open) toTitleLater.current?.();
    if (!closed || !caretHeld.current) return;
    caretHeld.current = false;
    // Where the caret goes a moment after: the code's start, or the title's.
    const away = codeBlockId ? () => getEditable(codeBlockId)?.isConnected === true && focusEditable(codeBlockId, "start")
      : () => getEditable(`title:${pageId}`)?.isConnected === true && focusTitleStartInPlace(pageId);
    if (toTitle && !chosenNow.current && editor && !editor.isDestroyed && away()) {
      queueMicrotask(() => {
        const held = document.activeElement;
        if (held instanceof HTMLElement && held !== document.body) held.blur();
        const timer = window.setTimeout(() => {
          giveUp();
          if (!document.activeElement || document.activeElement === document.body) away();
        }, TITLE_CARET_AFTER_MS);
        const giveUp = () => {
          window.clearTimeout(timer);
          window.removeEventListener("pointerdown", giveUp, true);
          if (toTitleLater.current === giveUp) toTitleLater.current = undefined;
        };
        toTitleLater.current?.();
        toTitleLater.current = giveUp;
        window.addEventListener("pointerdown", giveUp, true);
      });
      return;
    }
    // Closed by a row, the caret is back where it was in this same pass: the editor
    // writes its own place to the page as it takes the focus, before the layer gives
    // the focus back to the editor's element, which, focused as an element, put the
    // caret at the page's first line where the row had changed the block meanwhile
    // (2026-12-10: a code block's wrap or language chosen by the keys). The
    // caret is back where it was, by the keys and by the pointer alike.
    // A row that put the focus somewhere itself keeps it.
    const active = document.activeElement;
    if (!chosenNow.current && editor && !editor.isDestroyed && (!active || active === document.body || !active.isConnected)) editor.view.focus();
    window.requestAnimationFrame(() => {
      if (chosenNow.current || !editor || editor.isDestroyed) return;
      editor.view.focus();
    });
  }, [open, editor, pageId, codeBlockId, caretHeld]);
  return () => {
    // Gone for a fault in it, it wasn't put away: the caret is back in the line that was being written.
    dismissed.current = !closedForFault();
    latest.current.close();
  };
}
