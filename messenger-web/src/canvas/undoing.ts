// Taking back this screen's own changes to a canvas, and doing them again:
// one history for as long as its editor lasts.
import { AllSelection, NodeSelection, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { defaultDeleteFilter, defaultProtectedNodes, redo, relativePositionToAbsolutePosition, undo, ySyncPluginKey, yUndoPlugin, yUndoPluginKey } from "y-prosemirror";
import { UndoManager, type Doc, type RelativePosition, type XmlFragment } from "yjs";

// Where the caret stood, by the words it stood at (y-prosemirror).
// A block that was chosen is known by its ID too: put elsewhere, a block is made anew.
type Stood = { type: string; anchor: RelativePosition | null; head: RelativePosition | null; id?: string };
type Binding = { doc: Doc; type: XmlFragment; mapping: Parameters<typeof relativePositionToAbsolutePosition>[3]; beforeTransactionSelection: Stood | null };
type Step = { type: "undo" | "redo"; stackItem: { meta: Map<unknown, unknown> } };

function standAt(view: EditorView, { doc, type, mapping }: Binding, stood: Stood) {
  // All of it, however much of it is there now: no words it stood at to look for.
  if (stood.type === "all") return view.dispatch(view.state.tr.setSelection(new AllSelection(view.state.doc)));
  const placeOf = (place: RelativePosition | null) => place && relativePositionToAbsolutePosition(doc, type, place, mapping);
  const anchor = placeOf(stood.anchor);
  const head = placeOf(stood.head);
  if (anchor === null || head === null) return;
  const { state } = view;
  let at = anchor;
  if (stood.id) state.doc.descendants((one, place) => (one.attrs.id === stood.id && (at = place), true));
  const node = stood.type === "node" ? state.doc.nodeAt(at) : null;
  const chosen = node ? NodeSelection.create(state.doc, at)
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
  const kept = plugin.spec.state!;
  const apply = kept.apply;
  kept.apply = function (this: typeof plugin, transaction, was, before, state) {
    const now = apply.call(this, transaction, was, before, state);
    // What a plugin adds to a change (a new line's ID) is of that change: it stood where it did before that.
    if (transaction.getMeta("appendedTransaction") && now.prevSel !== was.prevSel) return { ...now, prevSel: was.prevSel };
    const stood = now.prevSel as Stood | null;
    if (stood && stood !== was.prevSel && before.selection instanceof NodeSelection) stood.id = String(before.selection.node.attrs.id ?? "") || undefined;
    return now;
  };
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
  // in it is a step of its own: told once the line is there.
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
