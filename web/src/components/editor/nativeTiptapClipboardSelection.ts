import { Extension } from "@tiptap/core";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { takeDomSelection } from "@/lib/tiptapDomSelection";

/**
 * A paste, copy or cut acts on the words the browser shows chosen, as a key
 * does (takeDomSelection): ⇧← moves the browser's selection at once but the
 * editor hears of it only in a later selectionchange, and a paste on its
 * heels read the editor's older selection — a link pasted over three
 * letters chosen with ⇧← linked the two the editor had heard of (2026-11-13,
 * a table's text cell, two runs in three). Every editor takes it first:
 * a page's text, its title, a database's fields and a formula.
 * While something drawn in the text holds the focus — a link in a table's
 * cell or on a card, a card, a line of a table of contents, a bookmark — they
 * are not the text's: its own selection stands elsewhere, on a page just
 * opened on its first block. A paste there took a database's place on the
 * screen and a cut deleted it. The text's editor leaves them to what holds
 * the focus and to the page (chosenCellPaste.ts, useBlockSelectionKeys) but
 * where the person left a caret in the text: a date closed with Escape or a
 * bookmark come back from, a paste goes on where they were writing. Words
 * chosen before it stay as they are.
 */
export const NativeTiptapClipboardSelection = Extension.create({
  name: "nativeClipboardSelection",
  // Before every other editor handler, which may read the selection.
  priority: 10_000,
  addProseMirrorPlugins() {
    // Whether the text has held the focus: the caret of a page just opened is nobody's.
    let written = false;
    const first = (view: Parameters<typeof takeDomSelection>[0]) => {
      const holder = view.dom.ownerDocument.activeElement;
      const elsewhere = holder && holder !== view.dom && view.dom.contains(holder);
      if (elsewhere && !(written && view.state.selection.empty)) return true;
      takeDomSelection(view);
      return false;
    };
    return [new Plugin({
      key: new PluginKey("nativeClipboardSelection"),
      props: { handleDOMEvents: { paste: first, copy: first, cut: first, focus: () => { written = true; return false; } } },
    })];
  },
});
