import type { NodeViewRenderer } from "@tiptap/core";
import type { Node as ProseNode, ResolvedPos } from "@tiptap/pm/model";
import { Plugin, PluginKey, Selection, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import { Decoration, DecorationSet, type EditorView } from "@tiptap/pm/view";
import { TOGGLE_BLOCK_TYPES } from "@/lib/blockSemantics";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { nativeProjectionMeta } from "./nativeTiptapBinding";
import { drawnInside } from "./blockOccurrences";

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
 *
 * So are the blocks held by the deepest one drawn (blockOccurrences.ts,
 * BLOCKS_DRAWN_DEEP), a row standing for them (InnerBlocksRow).
 */
const key = new PluginKey<DecorationSet>("closedToggleLines");
const CLOSED = { closedToggleLines: true };

const closedToggle = (node: ProseNode | null) => !!node && node.type.name === "nativeBlock"
  && TOGGLE_BLOCK_TYPES.has(node.attrs.kind as never) && (node.attrs.props as Record<string, unknown> | null)?.collapsed === true;

/** Whether a block's own aren't drawn in it: a closed toggle, or the deepest drawn, it being the `deep`th block one inside another. */
export const insideNotDrawn = (node: ProseNode | null, deep: number) => closedToggle(node)
  || node?.type.name === "nativeBlock" && !drawnInside(node.attrs.kind, deep);

/** How many blocks stand around a place, one inside another: each holds the next in its children. */
export const blocksAround = ($pos: ResolvedPos) => Math.ceil($pos.depth / 2);

/** Whether a node is the children of a block they aren't drawn in (insideNotDrawn), a closed toggle's mostly. */
export const closedToggleHolder = (node: ProseNode, parent: ProseNode | null, deep: number) =>
  node.type.name === "nativeChildren" && insideNotDrawn(parent, deep);

/**
 * The depth of the outermost closed toggle's children holding a place, 0 in
 * none: its lines aren't drawn, so a caret going past passes them all at once.
 */
export function closedToggleHolderDepth($pos: ResolvedPos) {
  for (let depth = 1; depth <= $pos.depth; depth++) if (closedToggleHolder($pos.node(depth), $pos.node(depth - 1), depth / 2)) return depth;
  return 0;
}

/**
 * `selection` with neither end in a closed toggle's lines, null where it has
 * none there. A caret goes to the end of the toggle's own line, and so does
 * what was chosen in its lines alone; of what was chosen through its edge,
 * the part still drawn stays chosen.
 */
function selectionDrawn(selection: Selection, doc: ProseNode): Selection | null {
  const { $from, $to } = selection, from = closedToggleHolderDepth($from), to = closedToggleHolderDepth($to);
  if (!from && !to) return null;
  const lineEnd = ($pos: ResolvedPos, depth: number) => Selection.near(doc.resolve($pos.before(depth)), -1);
  const within = from && to && $from.before(from) === $to.before(to);
  if (!within && selection instanceof TextSelection) {
    const start = from ? Selection.findFrom(doc.resolve($from.after(from)), 1, true)?.from : $from.pos;
    const end = to ? lineEnd($to, to).to : $to.pos;
    if (start !== undefined && start < end) return TextSelection.create(doc, ...(selection.anchor < selection.head ? [start, end] : [end, start]) as [number, number]);
  }
  return from ? lineEnd($from, from) : lineEnd($to, to);
}

/**
 * Whether lines hold a sub-page their reader can't open, itself not drawn
 * when they are (NativeTiptapBlockView.tsx). The server keeps its line from
 * whoever may not take it to the trash.
 */
function holdsPageNotOpen(lines: ProseNode) {
  let holds = false;
  lines.descendants((node) => {
    holds ||= node.attrs.kind === "child_page" && (node.attrs.props as Record<string, unknown> | null)?.pageLinkUnavailable === true;
    return !holds && !node.isTextblock;
  });
  return holds;
}

/**
 * The lines of a closed toggle chosen whole: words chosen from above it (from
 * the page's title too, `titled`) to the end of its own line, the last they
 * can reach there, choose the lines it holds with it, though they aren't
 * drawn. Where those lines start and end, null where none are chosen so, and
 * where a page not open to the reader is among them (holdsPageNotOpen): its
 * line stood with the toggle once the server refused their going, their words
 * already gone, and the reader had no way to know why.
 */
export function closedLinesChosen({ selection }: Pick<EditorState, "selection">, titled = false) {
  const { $from, $to } = selection, depth = $to.depth - 1;
  if (!(selection instanceof TextSelection) || depth < 1 || selection.empty && !titled || $to.parentOffset < $to.parent.content.size) return null;
  const toggle = $to.node(depth), lines = toggle.lastChild;
  if (!closedToggle(toggle) || !lines || lines.type.name !== "nativeChildren" || $from.pos >= $to.before(depth) && !titled) return null;
  if (holdsPageNotOpen(lines)) return null;
  const to = $to.end(depth);
  return { from: to - lines.nodeSize, to, toggle };
}

/**
 * Chosen words that went — deleted, cut, typed or pasted over — take the
 * lines of a closed toggle chosen whole with them, in the same step: its own
 * line gone, they came out under the line that was left, lines no one had
 * seen chosen or kept. Words dragged elsewhere leave them where they are.
 */
function closedLinesGone(transactions: readonly Transaction[], before: EditorState, tr: Transaction) {
  const chosen = closedLinesChosen(before);
  if (!chosen || transactions.some((one) => one.getMeta(nativeProjectionMeta) || one.getMeta("uiEvent") === "drop")) return false;
  const { from, to } = before.selection, went = (pos: number, side: 1 | -1) => {
    let gone = false;
    for (const { mapping } of transactions) {
      const mapped = mapping.mapResult(pos, side);
      gone ||= side > 0 ? mapped.deletedAfter : mapped.deletedBefore;
      pos = mapped.pos;
    }
    return { gone, pos };
  };
  if (!went(from, 1).gone || !went(to, -1).gone) return false;
  // The lines as they stand now, in whichever block they went to.
  const $first = tr.doc.resolve(went(chosen.from + 1, 1).pos), holder = $first.parent, first = chosen.toggle.lastChild!.firstChild!;
  if (holder.type.name !== "nativeChildren" || $first.nodeAfter?.attrs.id !== first.attrs.id) return false;
  const owner = $first.node($first.depth - 1), count = chosen.toggle.lastChild!.childCount, index = $first.index();
  // A toggle moved whole, its line as it was, keeps them.
  const stands = owner.attrs.id === chosen.toggle.attrs.id;
  if (stands && owner.firstChild!.eq(chosen.toggle.firstChild!)) return false;
  const at = $first.before($first.depth - 1);
  if (holder.childCount === count) tr.delete($first.before(), $first.after());
  else tr.delete($first.pos, $first.posAtIndex(Math.min(holder.childCount, index + count)));
  if (stands) lineInItsPlace(tr, at, before.selection.$from.node(-1));
  return true;
}

/**
 * Words chosen from a line's very start leave that line, emptied or with
 * what took their place, as they do with no toggle among them; a toggle at
 * their end that held lines stood on in its stead. All of a page's words
 * gone leave no line at all.
 */
function lineInItsPlace(tr: Transaction, at: number, line: ProseNode) {
  const toggle = tr.doc.nodeAt(at)!;
  if (tr.doc.childCount === 1 && at === 0 && toggle.childCount === 1 && !toggle.firstChild!.content.size) { tr.delete(0, toggle.nodeSize); return; }
  let kept = line.type !== toggle.type || line.firstChild!.type !== toggle.firstChild!.type;
  tr.doc.descendants((node) => { kept ||= node.attrs.id === line.attrs.id; return !kept && !node.isTextblock; });
  if (!kept) tr.setNodeMarkup(at, undefined, line.attrs);
}

/**
 * Ends a composition as leaving the text does, the text keeping the focus: a
 * toggle closing on the line a syllable was composed in left it open, and the
 * next one took its place there, out of sight, or went on in the line below
 * the toggle, where no ⌘Z brought the first back.
 */
export function endComposition(view: EditorView) {
  if (!imeComposing(view) || !view.hasFocus()) return;
  view.dom.blur();
  view.focus();
}

/** The marks for the closed toggles' children that start from `from` to `to` of `doc`. */
function marksIn(doc: ProseNode, from: number, to: number) {
  const marks: Decoration[] = [];
  // `deep`: how many blocks one inside another `parent` is the last of.
  const look = (parent: ProseNode, start: number, deep: number) => parent.forEach((node, offset) => {
    const pos = start + offset;
    if (pos + node.nodeSize <= from || pos >= to || node.isTextblock) return;
    if (!closedToggleHolder(node, parent, deep)) look(node, pos + 1, node.type.name === "nativeBlock" ? deep + 1 : deep);
    else if (pos >= from) marks.push(Decoration.node(pos, pos + node.nodeSize, {}, CLOSED));
  });
  look(doc, 0, 0);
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
  // Nobody sees a caret in lines that aren't drawn, and what they type there
  // went wherever the browser had put its own: with the caret in a toggle's
  // line and the toggle closed, by its arrow, by ⌘⌥T or by someone else, the
  // letters typed on went nowhere or into the page's first line, and over
  // words chosen there they took away lines no one saw. A step of the history
  // whose caret stood there comes back to the toggle's own line too.
  appendTransaction(transactions, before, state) {
    if (!transactions.some((transaction) => transaction.docChanged || transaction.selectionSet)) return null;
    const tr = state.tr, gone = transactions.some((transaction) => transaction.docChanged) && closedLinesGone(transactions, before, tr);
    const drawn = selectionDrawn(tr.selection, tr.doc);
    if (drawn) tr.setSelection(drawn);
    return gone || drawn ? tr.setMeta("addToHistory", false) : null;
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
