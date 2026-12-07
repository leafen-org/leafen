import { type RefObject, useLayoutEffect, useRef } from "react";
import { hideChosenWash } from "@/components/editor/chosenBlockShown";
import { focusBesidePage } from "@/components/editor/editorScope";
import { placeCaret } from "@/components/editor/focus";
import { matchesKeyboardShortcut } from "@/lib/keyboardShortcuts";
import { enterCameLast } from "@/lib/lastPress";

// A page's text: its blocks and its title, which Notion's page takes as one
// field — not a database page's name, nor a side peek's page, whose title is
// a field of its own there (rowOpenPress.ts).
const PAGE_TEXT = "[data-native-editor-content], [data-page-title-editor]:not([data-database-page-name])";
const SIDE_PEEK = "[data-row-peek-panel], [data-page-peek]";

/** The page's editor whose blocks are chosen, when Return pressed the control beside it that has the focus (the sidebar's search field). */
function choiceBesideReturn(focused: Element | null): HTMLElement | null {
  if (!enterCameLast()) return null;
  const root = document.querySelector('[data-editor-root] [data-selected="true"]')?.closest<HTMLElement>("[data-editor-root]:not([data-editor-nested])");
  return root && focusBesidePage(root, focused) ? root : null;
}

/** The title of the page whose text has the focus, if it has. */
function titleOfTextAt(focused: Element | null): HTMLElement | null {
  const text = focused instanceof HTMLElement ? focused.closest(PAGE_TEXT) : null;
  if (!text || text.closest(SIDE_PEEK)) return null;
  return text.closest("[data-page-search-root]")?.querySelector<HTMLElement>("[data-page-title-editor]:not([data-database-page-name])") ?? null;
}

/**
 * Search dismissed — by its key pressed again (⌘P or ⌘K), by Escape or by a
 * press beside it — after it was opened from a page's text, its title or its
 * blocks: the caret goes to the start of that page's title and the page stays
 * where it is, as Notion's (seen 2026-11-18 in Chrome at 1440, two tabs at
 * different times, nothing run in the page before the keys: after a click in
 * a line or in the middle of the title, ⌘P or ⌘K then ⌘P, ⌘K, Escape or a
 * press beside the window, one letter typed went in before the title's first
 * letter). Opened from anything else — the sidebar's "검색", whose button
 * Notion's Escape gives the focus back to — the focus goes back to it, as
 * the window's layer gives it (useOverlayLayer's restoreFocus); a result
 * opened from it gives it back there too, as Notion's (seen 2026-12-01 in
 * two tabs at two times: the sidebar's field ringed, the next Return opening
 * search again with its words chosen). Opened by Return on that field while
 * blocks of the page are chosen, Escape gives the focus to the page instead,
 * its blocks chosen but not drawn: a letter goes nowhere, ↓ and ↑ choose the
 * block under or over them, Backspace takes them away; opened so by a press,
 * by Space or with nothing chosen, it goes back to the field as above, as
 * Notion's (seen 2026-12-05 in Chrome at 1440 and 1280, a line chosen with
 * Escape and the field's window closed with Escape first, nothing run in the
 * page before the keys: Return in eight tabs from 12:04 to 17:08, the field
 * unringed, the line's wash gone and ↓ choosing the line under it; ↑, a
 * letter and Backspace once each; a press, Space and Return with nothing
 * chosen each in two tabs).
 */
export function useSearchDismissFocus(open: boolean, closeRef: RefObject<() => void>) {
  const title = useRef<HTMLElement | null>(null);
  const choice = useRef<HTMLElement | null>(null);
  const wasOpen = useRef(false);
  const dismissed = useRef<"" | "escape" | "other">("");
  // Read as it opens, before its search field takes the focus (useOverlayLayer reads its opener so).
  if (open && !wasOpen.current) {
    title.current = titleOfTextAt(document.activeElement);
    choice.current = choiceBesideReturn(document.activeElement);
  }
  wasOpen.current = open;
  // As it closes: called after useOverlayLayer, this runs once the window's
  // layer has let the focus go and before that layer gives it back to its
  // opener, which it then leaves where this puts it.
  useLayoutEffect(() => () => {
    const to = dismissed.current ? title.current : null;
    const kept = dismissed.current === "escape" ? choice.current : null;
    dismissed.current = "";
    if (to?.isConnected) placeCaret(to, "start", false);
    else if (kept?.isConnected) {
      // Ringless, as Notion's page takes it.
      kept.focus({ preventScroll: true, focusVisible: false } as FocusOptions);
      hideChosenWash(kept);
    }
  }, [open]);
  const dismissAs = (by: "escape" | "other") => {
    dismissed.current = by;
    closeRef.current();
  };
  const dismiss = () => dismissAs("other");
  const dismissByEscape = () => dismissAs("escape");
  /** The quick find key pressed again in the window closes it, as Notion's. */
  const dismissKey = (event: KeyboardEvent) => {
    if (!matchesKeyboardShortcut("quickFind", event)) return false;
    event.preventDefault();
    dismiss();
    return true;
  };
  /** Return with no result lit — none listed yet while it searches — does nothing, the window and its list kept, so
   *  the results coming in light their first row for the next Return (it closed the list, the results came in
   *  unlit and Return then did nothing, 2026-12-01). */
  const enterBeforeResults = (event: { preventDefault(): void }) => event.preventDefault();
  return { dismiss, dismissByEscape, dismissKey, enterBeforeResults };
}
