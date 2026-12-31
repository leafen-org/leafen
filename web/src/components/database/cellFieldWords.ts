/** A one-line field's editor as its element carries it (tiptap puts it on its view's element). */
type FieldEditor = {
  commands: { undo(): boolean };
  view: {
    state: { doc: { firstChild: { content: { size: number } } | null }; tr: { insertText(text: string, from: number, to: number): unknown } };
    dispatch(transaction: unknown): void;
  };
};

/**
 * Writes `text` in place of what a table cell's title or text field holds, as
 * its editor's own change, which it saves as it saves typing. For text typed
 * where the browser's editing commands are not there: outside a key (after a
 * press, Chrome refused insertText), or into a field without the focus.
 * False when `field` is no such editor.
 */
export function writeFieldWords(field: Element | null, text: string): boolean {
  const view = (field as (Element & { editor?: FieldEditor }) | null)?.editor?.view;
  const words = view?.state.doc.firstChild;
  if (!view || !words) return false;
  view.dispatch(view.state.tr.insertText(text, 1, 1 + words.content.size));
  return true;
}

/** Takes the last words written into the field back out of it, as ⌘Z in it does. */
export function undoFieldWords(field: Element | null) {
  (field as (Element & { editor?: FieldEditor }) | null)?.editor?.commands.undo();
}

// What writes the value of a cell whose editor opens in place of it: a link's, an address's, a number's.
const writers = new WeakMap<Element, (words: string) => void>();
const WRITTEN = "data-cell-words";

/** Says how the value `shown` draws is written, its cell chosen and its editor closed. */
export function writesCellWords(shown: Element | null, write: (words: string) => void) {
  if (!shown) return;
  shown.setAttribute(WRITTEN, "");
  writers.set(shown, write);
}

/** The writer of the chosen `cell`'s value, where it has one: words an input method makes on it are saved so as they are typed, as in its editor. */
export const cellWordsWriter = (cell: Element) => writers.get(cell.querySelector(`[${WRITTEN}]`) ?? cell);

// Fields whose chosen cell holds words composed in place of theirs, and what each field's editor does as they are let go.
const heldOver = new WeakSet<Element>();
const lettingGo = new WeakMap<Element, () => void>();

/**
 * Holds words over a table cell's title or text field: those an input method
 * composes on the chosen cell (chosenCellComposition.ts), not in the field
 * yet. A value saved elsewhere meanwhile waits, as it does for a composition
 * in the field itself (richTextCellEngine.ts follow): taken at once, the words
 * then went in place of it too, and what another person wrote was gone. Let go
 * by the function returned, the field takes it once what was held is in it.
 */
export function holdWordsOver(field: Element): () => void {
  heldOver.add(field);
  return () => {
    heldOver.delete(field);
    queueMicrotask(() => { if (!heldOver.has(field)) lettingGo.get(field)?.(); });
  };
}

// Each field's editor hears what is typed over it.
const over = new WeakMap<Element, (words: string | null) => void>();

/** Says what is typed over the field so far, letters still being made too, null as it is over no more: its editor keeps it on this device. */
export const sayWordsOver = (field: Element | null, words: string | null) => { if (field) over.get(field)?.(words); };

/** Hears what is typed over the field, as long as it stands. */
export function onWordsOver(field: Element, listener: (words: string | null) => void) {
  over.set(field, listener);
}

/** Whether words are held over the field. */
export const wordsHeldOver = (field: Element) => heldOver.has(field);

/** Hears the words held over the field let go, as long as it stands. */
export function onWordsLetGo(field: Element, listener: () => void) {
  lettingGo.set(field, listener);
}
