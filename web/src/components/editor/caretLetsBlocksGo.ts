import { Extension } from "@tiptap/core";
import { Plugin, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";

/** A caret, or words, in a line, a caption or code, with the keys its own. */
function writing(view: EditorView) {
  const { selection } = view.state;
  return !view.isDestroyed && view.editable && view.hasFocus() && selection instanceof TextSelection && selection.$head.parent.inlineContent;
}

/**
 * Calls `then` at once, or, asked while the mouse is down, once its press is
 * through. The browser and the engine give the page the focus, and a caret,
 * in the middle of a press on a picture or a divider, which chooses the block
 * and lets go of them as it ends (BlockFrame).
 */
function afterPress(then: () => void) {
  let press: { asked: boolean } | null = null;
  const down = () => { press = { asked: false }; };
  const up = () => {
    const ending = press;
    window.setTimeout(() => {
      if (!ending || press !== ending) return;
      press = null;
      if (ending.asked) then();
    });
  };
  // Dragged off, a press ends in a drop, which chooses what it moved itself; a key finds none under way.
  const over = () => { press = null; };
  const events = [["mousedown", down], ["mouseup", up], ["dragend", over], ["keydown", over]] as const;
  for (const [type, listener] of events) window.addEventListener(type, listener, true);
  return {
    ask: () => { if (press) press.asked = true; else then(); },
    stop: () => { for (const [type, listener] of events) window.removeEventListener(type, listener, true); },
  };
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
        const { ask, stop } = afterPress(() => { if (writing(view) && options.chosen?.().size) options.letGo?.(); });
        came = ask;
        return {
          update: (_view, before) => { if (!view.state.selection.eq(before.selection)) ask(); },
          destroy: () => { stop(); came = null; },
        };
      },
    })];
  },
});
