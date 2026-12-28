import { Extension } from "@tiptap/core";
import { AllSelection, Plugin, PluginKey, TextSelection } from "@tiptap/pm/state";
import { writesLetter } from "@/lib/fieldReads";
import { wordBegins } from "@/lib/titleMerge";

/*
 * One's own words in a field another writes in too (richTextCellEngine.ts
 * `follows`, pageTitleFollow.ts). What the other saved at the caret goes
 * before it, the caret going on after both's words, as a new word typed next
 * does. A letter typed next goes on the word being written, though: put after
 * the other's words, it made one word of the two and left one's own cut short.
 * One that would begin a word right before the other's goes after both's too.
 */

/** Where the words typed here end, the other's having come between them and the caret; and whether the caret stands where they were typed. */
type OwnWords = { end: number | null; typed: boolean };
const ownWords = new PluginKey<OwnWords>("fieldOwnWords");
const fresh: OwnWords = { end: null, typed: false };

/** `within`: whether the words the caret is in are such a field's; every one's in an editor that is a field. */
const ownWordsPlugin = (within: (words: string) => boolean = () => true) => new Plugin<OwnWords>({
  key: ownWords,
  state: {
    init: () => fresh,
    apply(transaction, own, before, after) {
      // Words from elsewhere are no step of the field's own.
      if (transaction.docChanged && transaction.getMeta("addToHistory") === false) {
        if (own.end !== null) return { ...own, end: transaction.mapping.map(own.end, -1) };
        if (!own.typed || !before.selection.empty || !after.selection.empty || !within(before.selection.$from.parent.type.name)) return own;
        const end = transaction.mapping.map(before.selection.from, -1);
        return end < after.selection.from ? { ...own, end } : own;
      }
      if (transaction.docChanged) return { end: null, typed: true };
      // The caret put back where it stands, as when another's words are read in, is no move of one's own.
      return transaction.selectionSet && !after.selection.eq(before.selection) ? fresh : own;
    },
  },
  props: {
    handleKeyDown(view, event) {
      const end = ownWords.getState(view.state)?.end ?? null;
      if (end === null || !view.state.selection.empty || !writesLetter(event)) return false;
      const { doc, tr } = view.state, { parent, parentOffset } = doc.resolve(end);
      const letters = (from: number, to: number) => parent.textBetween(Math.max(0, from), Math.min(to, parent.content.size), undefined, " ");
      if (!wordBegins(letters(parentOffset - 1, parentOffset), letters(parentOffset, parentOffset + 1))) view.dispatch(tr.setSelection(TextSelection.create(doc, end)));
      return false;
    },
  },
});

export const FieldOwnWords = Extension.create({
  name: "fieldOwnWords",
  addProseMirrorPlugins: () => [ownWordsPlugin(), new Plugin({
    // All of a field is its words, not the line that holds them: typed over that line, they were taken back with it, and
    // so was what another had written in it since.
    appendTransaction: (_transactions, _before, { doc, selection, tr }) => (selection instanceof AllSelection && doc.firstChild
      ? tr.setSelection(TextSelection.create(doc, 1, 1 + doc.firstChild.content.size)) : null),
  })],
});

/** A page's captions and table cells, which are written as fields are. */
export const PageFieldOwnWords = Extension.create({
  name: "pageFieldOwnWords",
  addProseMirrorPlugins: () => [ownWordsPlugin((words) => words === "nativeCaption" || words === "nativeTableCell")],
});
