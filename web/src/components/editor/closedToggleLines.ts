import type { NodeViewRenderer } from "@tiptap/core";
import type { Node as ProseNode, ResolvedPos } from "@tiptap/pm/model";
import { Plugin, PluginKey, Selection, type Transaction } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import { TOGGLE_BLOCK_TYPES } from "@/lib/blockSemantics";

/**
 * A closed toggle's lines aren't drawn until it opens. They were drawn and
 * hidden: the page made every line's view,
 * element and listeners — 330,000 elements for a closed toggle of 30,000
 * lines, the page first showing after 21 s at CPU ×2 and each press in it
 * looking through them all.
 *
 * The engine still holds the lines; their holder (the toggle's children)
 * is drawn without them while its toggle is closed: it draws no place for
 * them (no contentDOM), so the engine makes no view for any line in it. The
 * holders of closed toggles are marked by a decoration of their own, which
 * tells a holder's view it was made for a closed toggle or an open one; one
 * made for the other is made again (closesWithItsToggle). The marks are kept
 * as the page changes by looking again only where it changed, and never
 * inside a closed toggle's lines: a toggle opening is a change of the whole
 * toggle, which looks through what it holds then.
 */
const key = new PluginKey<DecorationSet>("closedToggleLines");
const CLOSED = { closedToggleLines: true };

const closedToggle = (node: ProseNode | null) => !!node && node.type.name === "nativeBlock"
  && TOGGLE_BLOCK_TYPES.has(node.attrs.kind as never) && (node.attrs.props as Record<string, unknown> | null)?.collapsed === true;

/** Whether a node is a closed toggle's children, which aren't drawn. */
export const closedToggleHolder = (node: ProseNode, parent: ProseNode | null) => node.type.name === "nativeChildren" && closedToggle(parent);

/**
 * The depth of the outermost closed toggle's children holding a place, 0 in
 * none: its lines aren't drawn, so a caret going past passes them all at once.
 */
export function closedToggleHolderDepth($pos: ResolvedPos) {
  for (let depth = 1; depth <= $pos.depth; depth++) if (closedToggleHolder($pos.node(depth), $pos.node(depth - 1))) return depth;
  return 0;
}

/** A caret a change leaves in a closed toggle's lines, where none can be seen, goes to the end of the toggle's own. */
export function caretOutOfClosedToggle(tr: Transaction) {
  const { $head } = tr.selection, depth = closedToggleHolderDepth($head);
  return depth ? tr.setSelection(Selection.near(tr.doc.resolve($head.before(depth)), -1)) : tr;
}

/** The marks for the closed toggles' children that start from `from` to `to` of `doc`. */
function marksIn(doc: ProseNode, from: number, to: number) {
  const marks: Decoration[] = [];
  doc.nodesBetween(from, to, (node, pos, parent) => {
    if (!closedToggleHolder(node, parent)) return true;
    if (pos >= from) marks.push(Decoration.node(pos, pos + node.nodeSize, {}, CLOSED));
    return false;
  });
  return marks;
}

export const closedToggleLines = () => new Plugin<DecorationSet>({
  key,
  state: {
    init: (_config, state) => DecorationSet.create(state.doc, marksIn(state.doc, 0, state.doc.content.size)),
    apply(tr, marks, before, after) {
      if (!tr.docChanged) return marks;
      const kept = marks.map(tr.mapping, tr.doc);
      const start = before.doc.content.findDiffStart(after.doc.content);
      if (start === null) return kept;
      const end = before.doc.content.findDiffEnd(after.doc.content)?.b ?? start;
      const from = Math.min(start, end), to = Math.max(start, end);
      const stale = kept.find(from, to, (spec) => spec === CLOSED).filter((mark) => mark.from >= from);
      return kept.remove(stale).add(after.doc, marksIn(after.doc, from, to));
    },
  },
  props: { decorations: (state) => key.getState(state) },
});

const closedIn = (decorations: readonly Decoration[]) => decorations.some((mark) => mark.spec === CLOSED);

/**
 * A toggle's children's view: one made for a closed toggle draws no place
 * for its lines; told its toggle opened or closed, it asks to be made again.
 */
export function closesWithItsToggle(renderer: NodeViewRenderer): NodeViewRenderer {
  return (props) => {
    const view = renderer(props);
    const closed = closedIn(props.decorations);
    if (closed) Object.defineProperty(view, "contentDOM", { value: null, configurable: true });
    const update = view.update?.bind(view);
    view.update = (node, decorations, inner) => (
      closedIn(decorations) === closed && (update ? update(node, decorations, inner) : node.type === props.node.type)
    );
    return view;
  };
}
