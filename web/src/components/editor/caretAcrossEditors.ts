import { Selection, TextSelection, type EditorState } from "@tiptap/pm/state";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { inlineDatabaseTitleJoin } from "@/lib/inlineDatabaseRequests";
import type { ResolvedPos } from "@tiptap/pm/model";
import type { EditorView } from "@tiptap/pm/view";
import { caretStep, stepLeavesText } from "./caretStep";
import { nativeTiptapEditorAround, nativeTiptapEditorsWithin } from "./nativeTiptapFocus";
import { mergedCellCaret } from "./simpleTableMerges";
import { blocksAround, closedToggleHolder, closedToggleHolderDepth } from "./closedToggleLines";

// A synced copy of another page's original — a block or the page's whole
// body — draws its original with an editor of its own inside the page's. The
// caret goes into and out of it as it goes between any two lines (copies of
// a block and of a page's body: ↓ from the line above, and → at its end, go
// to the copy's first line, ↑ and ← from the line below to its last; ↓ and →
// from its last line go to the line below, ↑ from its first to the line
// above; ↑↓ keep the caret's place across). Before, an arrow went past the
// copy to the line after it, and ↓ from its last line went to the page's
// line before it.
//
// A database's name in the page is text too: ↓ and → from the line above it
// go to the name's start, and from the name on to the text after the
// database, or back to the text before it. Before, they went past the
// database, and ↓ at the name's end went up to the line above it.

/** Whether the text at a place is drawn: one in a collapsed toggle is not. */
export function shown(view: EditorView, pos: number) {
  // A closed toggle's lines have no place drawn: the place read would be the toggle's own (closedToggleLines.ts).
  if (closedToggleHolderDepth(view.state.doc.resolve(pos))) return false;
  const dom = view.domAtPos(pos).node;
  const element = dom instanceof Element ? dom : dom.parentElement;
  return !!element && element.getClientRects().length > 0;
}

/**
 * The next text the reader can see from `pos` that way: a collapsed
 * toggle's lines are skipped; a table cell a merged cell stands over leads
 * into the merged cell, at its near end (← at the
 * start of the cell right of one goes to its end), unless the caret is
 * leaving that merged cell.
 */
export function visibleText(view: EditorView, state: EditorState, pos: number, dir: 1 | -1, leaving?: ResolvedPos) {
  let found = Selection.findFrom(state.doc.resolve(pos), dir, true);
  while (found && !shown(view, found.from)) {
    // A closed toggle's lines are passed in one step, not a line at a time (30,000 for a long one).
    const closed = closedToggleHolderDepth(found.$from);
    const merged = closed ? null : mergedCellCaret(view, found.from, dir < 0);
    if (merged !== null && state.doc.resolve(merged).parent !== leaving?.parent) return TextSelection.create(state.doc, merged);
    found = Selection.findFrom(state.doc.resolve(dir > 0 ? found.$from.after(closed || undefined) : found.$from.before(closed || undefined)), dir, true);
  }
  return found;
}

/**
 * A place in `entry`'s text on its line nearest the way the caret came — its
 * first line going down, its last going up — at `left` across, held inside
 * the text's own width.
 */
export function atAcross(view: EditorView, entry: Selection, left: number) {
  const line = view.coordsAtPos(entry.head);
  const x = acrossInText(view, entry.$head, left);
  const hit = view.posAtCoords({ left: x, top: (line.top + line.bottom) / 2 });
  return hit && view.state.doc.resolve(hit.pos).parent === entry.$head.parent ? TextSelection.create(view.state.doc, hit.pos) : entry;
}

/**
 * `left` held inside the words' own width on the line of the text holding
 * `$pos`: left of a list item's words, on its bullet, number or box, it is
 * the line's start, as the marker stands for none of its letters (the place
 * read there was the line's end).
 */
export function acrossInText(view: EditorView, $pos: ResolvedPos, left: number) {
  const at = view.domAtPos($pos.start()).node;
  const text = (at instanceof Element ? at : at.parentElement)?.closest("[data-rt-editable]") ?? view.nodeDOM($pos.before());
  const box = text instanceof Element ? text.getBoundingClientRect() : null;
  return box && box.width > 2 ? Math.min(Math.max(left, box.left + 1), box.right - 1) : left;
}

type Way = { dir: 1 | -1; vertical: boolean; left: number; line?: { top: number; bottom: number } };

/** A place with a caret of its own standing among the view's lines, and the caret's way into it. */
type Stop = { dom: Element; pos: number; enter(way: Way): boolean };

/**
 * The name of the inline database at a place, when the caret can go into it:
 * null for any other block, a linked view, and a name not shown or not the
 * reader's to change.
 */
export function databaseNameAt(view: EditorView, pos: number) {
  const node = view.state.doc.nodeAt(pos), dom = view.nodeDOM(pos);
  if (node?.attrs.kind !== "inline_database" || !(dom instanceof Element)) return null;
  const title = inlineDatabaseTitleJoin(String(node.attrs.sourceId || node.attrs.id), dom);
  return title?.caretAtStart ? { caretAtStart: title.caretAtStart } : null;
}

/** Whether a place across the page is off the column a block stands in, one the caret isn't in. */
function offItsColumn(view: EditorView, from: number, pos: number, left: number) {
  const $block = view.state.doc.resolve(pos);
  for (let depth = $block.depth; depth > $block.sharedDepth(from); depth--) {
    if ($block.node(depth).attrs.kind !== "column") continue;
    const column = view.nodeDOM($block.before(depth));
    if (!(column instanceof Element)) return false;
    const box = column.getBoundingClientRect();
    return left < box.left || left > box.right;
  }
  return false;
}

/**
 * The first place with a caret of its own — a copy's editor or, going on, a
 * database's name — standing between `from` and the view's next text that
 * way (to its end with none); a vertical move takes only one below or above
 * the caret's line, not one beside it in a column. Null with none.
 */
function stopBetween(view: EditorView, from: number, entry: Selection | null, way: Way) {
  const { doc } = view.state;
  const [low, high] = way.dir > 0 ? [from, entry ? entry.from : doc.content.size] : [entry ? entry.to : 0, from];
  const found: Stop[] = [];
  if (low < high) {
    doc.nodesBetween(low, high, (node, pos, parent) => {
      // A closed toggle's lines draw no editor.
      if (closedToggleHolder(node, parent, blocksAround(doc.resolve(pos)))) return false;
      if (node.type.name !== "nativeBlock") return true;
      const dom = view.nodeDOM(pos);
      if (!(dom instanceof Element)) return true;
      const name = way.dir > 0 ? databaseNameAt(view, pos) : null;
      if (name) { found.push({ dom, pos, enter: () => { name.caretAtStart(); return true; } }); return false; }
      const inner = nativeTiptapEditorsWithin(dom, view);
      found.push(...inner.map((editor): Stop => ({ dom: editor.dom, pos, enter: (into) => enter(editor, into) })));
      return inner.length === 0;
    });
  }
  const placed = found.filter(({ dom, pos }) => {
    if (!way.line) return true;
    const box = dom.getBoundingClientRect();
    return (way.dir > 0 ? box.top >= way.line.bottom - 2 : box.bottom <= way.line.top + 2) && !offItsColumn(view, from, pos, way.left);
  });
  return (way.dir > 0 ? placed : placed.reverse())[0] ?? null;
}

/** The caret into an editor at its edge the way it comes, deeper in where its edge is another's; false when it shows no text. */
function enter(view: EditorView, way: Way): boolean {
  if (!view.editable) return false;
  const edge = way.dir > 0 ? 0 : view.state.doc.content.size;
  const entry = visibleText(view, view.state, edge, way.dir);
  if (stopBetween(view, edge, entry, { ...way, line: undefined })?.enter(way)) return true;
  if (!entry) return false;
  place(view, way.vertical ? atAcross(view, entry, way.left) : entry);
  return true;
}

function place(view: EditorView, selection: Selection) {
  view.dispatch(view.state.tr.setSelection(selection).scrollIntoView());
  view.focus();
}

/**
 * Past the edge of a copy's editor, into the editor around it: its next
 * text after the copy that way, or another copy's first; on out from there
 * at its edge too. False with no editor around.
 */
function leave(view: EditorView, way: Way): boolean {
  const outer = nativeTiptapEditorAround(view);
  if (!outer) return false;
  let holder: { pos: number; size: number } | null = null;
  outer.state.doc.descendants((node, pos) => {
    const dom = outer.nodeDOM(pos);
    if (!(dom instanceof Element) || !dom.contains(view.dom)) return false;
    if (node.type.name === "nativeBlock") holder = { pos, size: node.nodeSize };
    return true;
  });
  const held = holder as { pos: number; size: number } | null;
  if (!held) return false;
  const from = way.dir > 0 ? held.pos + held.size : held.pos;
  const entry = visibleText(outer, outer.state, from, way.dir);
  if (stopBetween(outer, from, entry, { ...way, line: undefined })?.enter(way)) return true;
  if (entry) {
    place(outer, way.vertical ? atAcross(outer, entry, way.left) : entry);
    return true;
  }
  return leave(outer, way);
}

/**
 * Moves the caret at a line's edge across into a database's name, or into or
 * out of a copy's editor,
 * when that is where the arrow goes next (`entry`: the view's own next text
 * that way); false when the view moves it itself. At a copy's last line with
 * nothing after it anywhere, the caret stays in it.
 */
export function caretAcrossEditors(view: EditorView, $head: ResolvedPos, dir: 1 | -1, vertical: boolean, entry: Selection | null) {
  const here = view.coordsAtPos($head.pos);
  const way: Way = { dir, vertical, left: here.left, line: vertical ? { top: here.top, bottom: here.bottom } : undefined };
  if (stopBetween(view, dir > 0 ? $head.after() : $head.before(), entry, way)?.enter(way)) return true;
  if (entry) return false;
  return leave(view, way) || nativeTiptapEditorAround(view) !== null;
}

/**
 * A key at the edge of a database's name in a page takes the caret on to the
 * text after the database, or back to the text before it; with none that way
 * it stays in the name. False for a key that moves within the name, and for
 * a name in no page's text (a database open alone).
 */
export function caretOutOfDatabaseName(name: EditorView, event: KeyboardEvent) {
  const { selection } = name.state;
  if (imeComposing(name) || imeComposing(event) || !(selection instanceof TextSelection) || !selection.empty) return false;
  const step = caretStep(name, event);
  if (!step || step.inLine || !stepLeavesText(name, step) || !nativeTiptapEditorAround(name)) return false;
  leave(name, { dir: step.dir, vertical: step.vertical, left: name.coordsAtPos(selection.head).left });
  return true;
}
