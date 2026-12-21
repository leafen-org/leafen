// Taking back this screen's own changes to a canvas, and doing them again:
// one history for as long as its editor lasts.
import { AllSelection, NodeSelection, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { defaultDeleteFilter, defaultProtectedNodes, redo, relativePositionToAbsolutePosition, undo, ySyncPluginKey, yUndoPlugin, yUndoPluginKey } from "y-prosemirror";
import { UndoManager, type Doc, type RelativePosition, type XmlFragment } from "yjs";

// Where the caret stood, by the words it stood at (y-prosemirror).
type Stood = { type: string; anchor: RelativePosition | null; head: RelativePosition | null };
type Binding = { doc: Doc; type: XmlFragment; mapping: Parameters<typeof relativePositionToAbsolutePosition>[3]; beforeTransactionSelection: Stood | null };
type Step = { type: "undo" | "redo"; stackItem: { meta: Map<unknown, unknown> } };

function standAt(view: EditorView, { doc, type, mapping }: Binding, stood: Stood) {
  const placeOf = (place: RelativePosition | null) => place && relativePositionToAbsolutePosition(doc, type, place, mapping);
  const anchor = placeOf(stood.anchor);
  const head = placeOf(stood.head);
  if (anchor === null || head === null) return;
  const { state } = view;
  const node = stood.type === "node" ? state.doc.nodeAt(anchor) : null;
  const chosen = stood.type === "all" ? new AllSelection(state.doc)
    : node ? NodeSelection.create(state.doc, anchor)
    : TextSelection.between(state.doc.resolve(anchor), state.doc.resolve(head));
  view.dispatch(state.tr.setSelection(chosen).scrollIntoView());
}

/** The editor's undo. An editor makes every plugin's view anew whenever one
 * joins or leaves it — the bar over chosen words does as it is drawn —, and
 * y-prosemirror's own view ends the history as it goes. Here the history is
 * the editor's: a view only keeps where the caret stood and puts it back,
 * and the history ends with the editor (endUndoing). */
export function undoing(fragment: XmlFragment) {
  const history = new UndoManager(fragment, {
    trackedOrigins: new Set([ySyncPluginKey]),
    deleteFilter: (item) => defaultDeleteFilter(item, defaultProtectedNodes),
    captureTransaction: (change) => change.meta.get("addToHistory") !== false,
  });
  const plugin = yUndoPlugin({ undoManager: history });
  plugin.spec.view = (view: EditorView) => {
    const binding = (ySyncPluginKey.getState(view.state) as { binding: Binding }).binding;
    // Before what was written, or before the step that took it back.
    const added = ({ stackItem, type }: Step) => {
      const stepped = type === "redo" || history.redoing;
      stackItem.meta.set(undoing, stepped ? binding.beforeTransactionSelection : (yUndoPluginKey.getState(view.state) as { prevSel: Stood | null }).prevSel);
    };
    const popped = ({ stackItem }: Step) => {
      const stood = stackItem.meta.get(undoing) as Stood | null | undefined;
      if (stood) standAt(view, binding, stood);
    };
    history.on("stack-item-added", added);
    history.on("stack-item-popped", popped);
    return {
      destroy: () => {
        history.off("stack-item-added", added);
        history.off("stack-item-popped", popped);
      },
    };
  };
  // A new line is taken back with the words before it, and what is written
  // in it is a step of its own, as Slack's: told once the line is there.
  const lineMade = () => void window.setTimeout(() => history.stopCapturing());
  plugin.props.handleDOMEvents = {
    keydown: (_view, event) => {
      if (event.key === "Enter" && !event.isComposing) lineMade();
      return false;
    },
    beforeinput: (view, event) => {
      if (event.inputType === "insertParagraph") lineMade();
      // Undo and redo of the browser's own menu, or a shake of the phone.
      const step = event.inputType === "historyUndo" ? undo : event.inputType === "historyRedo" ? redo : null;
      if (!step) return false;
      event.preventDefault();
      step(view.state);
      return true;
    },
  };
  return plugin;
}

/** Ends an editor's history, as the editor goes. */
export function endUndoing(state: Parameters<typeof yUndoPluginKey.getState>[0]): void {
  (yUndoPluginKey.getState(state) as { undoManager: UndoManager } | undefined)?.undoManager.destroy();
}
