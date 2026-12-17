import { Extension } from "@tiptap/core";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { Decoration, DecorationSet, type EditorView } from "@tiptap/pm/view";
import { touchScreen } from "@/lib/screenKind";

const caretLineKey = new PluginKey<boolean>("nativeTiptapCaretLine");

/** A block's row (BlockFrame), which holds its handles and its text. */
const ROW = "[data-block-id] > [role='group'][data-type]";

/**
 * The row of the line the caret stands in, on a touch screen, whose rules
 * show that row's "+ ⋮⋮" (EditorBlockHandles.module.css). The row is marked
 * here rather than found from the line by a relational rule: a rule that
 * reached from the handles into their row's text made the browser restyle
 * everything the row holds whenever a caret came to its line or left it,
 * on any screen (some 1.3 s at CPU ×1 for an open toggle of 30,000 lines).
 */
function caretRow(view: EditorView) {
  const { selection } = view.state;
  if (!caretLineKey.getState(view.state) || !selection.empty || selection.$from.parent.type.name !== "nativeText" || !touchScreen()) return undefined;
  const line = view.nodeDOM(selection.$from.before());
  return line instanceof Element ? line.closest(ROW) : null;
}

/**
 * Marks the text line the caret stands in while the editor has focus: its
 * view carries `data-caret-block` (touchTypingHandles, drawnHandles) and its
 * row, on a touch screen, `data-caret-row`, for that line's handles alone to
 * show (EditorBlockHandles.module.css); empty, the line carries
 * `data-caret-line`, so that line alone shows its hint (EditorText.module.css).
 */
export const NativeTiptapCaretLine = Extension.create({
  name: "nativeTiptapCaretLine",
  addProseMirrorPlugins() {
    let editorView: EditorView | null = null;
    return [new Plugin<boolean>({
      key: caretLineKey,
      state: {
        init: () => false,
        apply: (transaction, focused) => transaction.getMeta(caretLineKey) ?? focused,
      },
      view: (view) => {
        editorView = view;
        let marked: Element | null = null;
        let later = 0;
        const mark = () => {
          const row = caretRow(view);
          if ((row ?? null) !== marked) {
            marked?.removeAttribute("data-caret-row");
            row?.setAttribute("data-caret-row", "");
            marked = row ?? null;
          }
          return row;
        };
        // A line just made (Enter's) has its row drawn by the next frame.
        const update = () => {
          window.cancelAnimationFrame(later);
          later = 0;
          if (mark() === null) later = window.requestAnimationFrame(() => { later = 0; if (!view.isDestroyed) mark(); });
        };
        update();
        return {
          update,
          destroy: () => {
            window.cancelAnimationFrame(later);
            marked?.removeAttribute("data-caret-row");
            marked = null;
            editorView = null;
          },
        };
      },
      // Focus comes with the change that places the caret; a change made at
      // focus itself would put a pressed caret back where it was.
      appendTransaction: (_transactions, _before, state) => {
        const focused = editorView?.hasFocus() ?? false;
        return caretLineKey.getState(state) === focused ? null
          : state.tr.setMeta(caretLineKey, focused).setMeta("addToHistory", false);
      },
      props: {
        handleDOMEvents: {
          // Leaving moves no caret: a step-less change carries it once focus is gone.
          blur: (view) => {
            window.setTimeout(() => {
              if (!view.isDestroyed && !view.hasFocus() && caretLineKey.getState(view.state)) {
                view.dispatch(view.state.tr.setMeta(caretLineKey, false).setMeta("addToHistory", false));
              }
            }, 0);
            return false;
          },
        },
        decorations: (state) => {
          const { selection } = state;
          const line = selection.$from.parent;
          if (!caretLineKey.getState(state) || !selection.empty || line.type.name !== "nativeText") return null;
          const at = selection.$from.before();
          return DecorationSet.create(state.doc, [Decoration.node(at, at + line.nodeSize,
            line.content.size > 0 ? { "data-caret-block": "true" } : { "data-caret-block": "true", "data-caret-line": "true" })]);
        },
      },
    })];
  },
});
