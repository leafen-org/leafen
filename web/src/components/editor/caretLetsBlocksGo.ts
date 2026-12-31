import { Extension } from "@tiptap/core";
import { Plugin, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { oncePressIsThrough } from "@/lib/oncePressIsThrough";

/** A caret, or words, in a line, a caption or code, with the keys its own. */
function writing(view: EditorView) {
  const { selection } = view.state;
  return !view.isDestroyed && view.editable && view.hasFocus() && selection instanceof TextSelection && selection.$head.parent.inlineContent;
}

/**
 * A caret in the page's text and chosen blocks never stand together: the keys
 * are the one's or the others'. Every way of choosing blocks takes the focus
 * from the text; here a caret come to the text lets go of the blocks, however
 * it came — in the line a title's Enter or a handle's "+" makes, with a step
 * of the history, as a menu closes. A block left chosen beside the caret took
 * no key while it stood there, and the next ⌫ after the text let go of the
 * focus — a paste, its Undo — sent it to the trash.
 */
export const CaretLetsBlocksGo = Extension.create<{ chosen?(): ReadonlySet<string>; letGo?(): void }>({
  name: "caretLetsBlocksGo",
  addOptions: () => ({}),
  addProseMirrorPlugins() {
    const { options } = this;
    let came: (() => void) | null = null;
    return [new Plugin({
      props: { handleDOMEvents: { focus: () => { came?.(); return false; } } },
      view: (view) => {
        const { ask, stop } = oncePressIsThrough(() => { if (writing(view) && options.chosen?.().size) options.letGo?.(); });
        came = ask;
        return {
          update: (_view, before) => { if (!view.state.selection.eq(before.selection)) ask(); },
          destroy: () => { stop(); came = null; },
        };
      },
    })];
  },
});
