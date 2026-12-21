import { Plugin, PluginKey, type Transaction } from "@tiptap/pm/state";

const key = new PluginKey("projectionKeepsMarks");

/**
 * Marks turned on for the next letter (⌘B, ⌘I, ⌘U, ⌘E with no words chosen)
 * stay on through a change drawn from elsewhere — the page's blocks or words
 * drawn again from the server or another person (`projected`) — while the
 * caret stands where it stood, in the same words: the editor otherwise drops
 * them at any change of its document. A line moved last on its own page,
 * ⌘B and a letter typed at once: the move's answer was drawn between the two,
 * and the letter came plain (as did one typed after ⌘B while someone else
 * wrote on the page). A caret moved, or a change made here, lets them go as
 * before.
 */
export function projectionKeepsMarks(projected: (transaction: Transaction) => boolean, mark: (transaction: Transaction) => Transaction) {
  return new Plugin({
    key,
    appendTransaction(transactions, before, after) {
      const marks = before.storedMarks;
      if (!marks?.length || after.storedMarks || !before.selection.empty || !after.selection.empty
        || !transactions.every((transaction) => projected(transaction))) return null;
      const was = before.selection.$head, is = after.selection.$head;
      if (was.parentOffset !== is.parentOffset || was.parent.type !== is.parent.type || was.parent.textContent !== is.parent.textContent) return null;
      return mark(after.tr.setStoredMarks(marks).setMeta("addToHistory", false));
    },
  });
}
