import type { Node as ProseMirrorNode } from "@tiptap/pm/model";
import { Plugin, PluginKey, type Transaction } from "@tiptap/pm/state";
import type { Step } from "@tiptap/pm/transform";
import { Decoration, DecorationSet } from "@tiptap/pm/view";

const key = new PluginKey<DecorationSet>("nativeSuggestionSplits");

type Removal = { id: string; value: string };

/** The suggested removal an annotation holds, by its id and the annotation's whole value. */
function removalOf(node: ProseMirrorNode | null): Removal | null {
  const value = node?.isText ? node.marks.find((mark) => mark.type.name === "nativeAnnotation")?.attrs.stringValue : undefined;
  if (typeof value !== "string") return null;
  try {
    const parsed = JSON.parse(value) as { suggestion?: unknown; suggestionId?: unknown };
    return parsed.suggestion === "delete" && typeof parsed.suggestionId === "string" ? { id: parsed.suggestionId, value } : null;
  } catch {
    return null;
  }
}

/** The marked pieces of one line. */
function lineSplits(node: ProseMirrorNode, pos: number, found: Decoration[]) {
  let previous: { removal: Removal; from: number; to: number } | null = null;
  node.forEach((child, offset) => {
    const removal = removalOf(child);
    const from = pos + 1 + offset;
    if (removal && previous && previous.removal.id === removal.id && previous.removal.value !== removal.value) {
      found.push(Decoration.inline(previous.from, previous.to, { "data-suggestion-split": "end" }));
    }
    previous = removal ? { removal, from, to: from + child.nodeSize } : null;
  });
}

function splits(doc: ProseMirrorNode): DecorationSet {
  const found: Decoration[] = [];
  doc.descendants((node, pos) => {
    if (!node.isTextblock) return true;
    lineSplits(node, pos, found);
    return false;
  });
  return found.length ? DecorationSet.create(doc, found) : DecorationSet.empty;
}

// More steps than this in one change have the page read whole.
const MOST_STEPS_FOLLOWED = 64;

/**
 * The pieces after a change, read again only in the lines it touched: read
 * through the whole page, each letter typed in a page of 30,000 lines read
 * them all (2026-12-06). A step that says neither its range nor its place
 * has the page read whole, and so do many steps at once: each step's lines
 * are carried through every step after it, and 10,000 lines turned into
 * headings at once carried 50 million, each looked for from the page's top.
 */
function splitsAfter(tr: Transaction, set: DecorationSet): DecorationSet {
  if (tr.steps.length > MOST_STEPS_FOLLOWED) return splits(tr.doc);
  const touched: [number, number][] = [];
  for (let index = 0; index < tr.steps.length; index++) {
    const step = tr.steps[index] as Step & { from?: number; to?: number }, after = tr.mapping.slice(index + 1);
    const ranges: [number, number][] = [];
    step.getMap().forEach((_from, _to, from, to) => { ranges.push([from, to]); });
    // A mark's step moves nothing: its own range.
    if (!ranges.length && typeof step.from === "number" && typeof step.to === "number") ranges.push([step.from, step.to]);
    if (!ranges.length) return splits(tr.doc);
    for (const [from, to] of ranges) touched.push([after.map(from, -1), after.map(to, 1)]);
  }
  let next = set.map(tr.mapping, tr.doc);
  const size = tr.doc.content.size;
  for (const [from, to] of touched) tr.doc.nodesBetween(Math.max(0, from - 1), Math.min(size, to + 1), (node, pos) => {
    if (!node.isTextblock) return true;
    next = next.remove(next.find(pos, pos + node.nodeSize));
    const found: Decoration[] = [];
    lineSplits(node, pos, found);
    if (found.length) next = next.add(tr.doc, found);
    return false;
  });
  return next;
}

/**
 * A suggested removal that a comment's edge splits into pieces, each drawn
 * as its own span, keeps 2px after each piece another piece of it follows
 * (margin-inline-end 2px on the piece before the comment's edge, either way
 * across it; none on a removal left whole or on its last piece). The piece
 * is marked here, for the
 * annotation mark's editors (nativeTiptapSchema.ts), and its span spaced in
 * EditorInlineMarks.module.css.
 */
export function suggestionSplitsPlugin() {
  return new Plugin<DecorationSet>({
    key,
    state: {
      init: (_config, state) => splits(state.doc),
      apply: (tr, set) => tr.docChanged ? splitsAfter(tr, set) : set,
    },
    props: { decorations: (state) => key.getState(state) },
  });
}
