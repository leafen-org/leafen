/** A one-line field's editor as its element carries it (tiptap puts it on its view's element). */
type FieldEditor = {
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

/** Whether words are held over the field. */
export const wordsHeldOver = (field: Element) => heldOver.has(field);

/** Hears the words held over the field let go, as long as it stands. */
export function onWordsLetGo(field: Element, listener: () => void) {
  lettingGo.set(field, listener);
}
