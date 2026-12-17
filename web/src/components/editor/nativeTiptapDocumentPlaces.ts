import type { NodeViewRenderer } from "@tiptap/core";
import type { Node as PMNode } from "@tiptap/pm/model";

// Where each node of a document sits: where it starts, the block that owns
// it (itself, for a block) and how many blocks stand above it. Made in one
// walk once many node views of the same document ask, as a page opening
// draws them all; until then, and for a node that appears twice, a view
// asks the engine, which walks along the node's siblings each time. Each of
// a long page's node views asked, a walk along its siblings each time
// (2026-10-16); the few views an edit or a paste draws again walked the
// whole document for the second of them (2026-11-15: 0.7 ms of a paste's
// press in a 1,031-block page at CPU ×2).
export type NodePlace = { start: number; owner: PMNode | null; depth: number } | "twice";
type DocumentPlaces = { byNode: Map<PMNode, NodePlace>; byStart: Map<number, NodePlace> };
const documentPlaces = new WeakMap<PMNode, DocumentPlaces | number>();
// How many asks about a document come before it is walked.
const ASKS_BEFORE_WALK = 32;

function placesOf(doc: PMNode): DocumentPlaces | undefined {
  const known = documentPlaces.get(doc) ?? 0;
  if (typeof known !== "number") return known;
  if (known < ASKS_BEFORE_WALK) { documentPlaces.set(doc, known + 1); return undefined; }
  const byNode = new Map<PMNode, NodePlace>(), byStart = new Map<number, NodePlace>();
  const walk = (parent: PMNode, contentStart: number, ownerAbove: PMNode | null, blocksAbove: number) => parent.forEach((child, offset) => {
    const block = child.type.name === "nativeBlock", start = contentStart + offset;
    const place = { start, owner: block ? child : ownerAbove, depth: blocksAbove };
    byNode.set(child, byNode.has(child) ? "twice" : place);
    byStart.set(start, byStart.has(start) ? "twice" : place);
    if (child.childCount) walk(child, start + 1, block ? child : ownerAbove, blocksAbove + (block ? 1 : 0));
  });
  walk(doc, 0, null, 0);
  const places = { byNode, byStart };
  documentPlaces.set(doc, places);
  return places;
}

/** Where a node sits in a document, once it is walked; undefined before, and for a node it doesn't hold. */
export function placeOf(doc: PMNode, node: PMNode): NodePlace | undefined {
  return placesOf(doc)?.byNode.get(node);
}

/** Where the node starting at a position of a document sits, once it is walked. */
export function placeAt(doc: PMNode, start: number): NodePlace | undefined {
  return placesOf(doc)?.byStart.get(start);
}

// The engine's own drawing of a node view, as far as its place goes: the
// view it was made from, the node it draws and the step from where the node
// starts to where its content does.
type EngineDrawing = { spec?: unknown; node: PMNode; border: number };
const startsFromDocument = new WeakSet<object>();

// The engine's reading of where a drawing's content starts, from its class.
function engineContentStart(drawing: object): (() => number) | undefined {
  for (let kind = Object.getPrototypeOf(drawing); kind; kind = Object.getPrototypeOf(kind)) {
    const read = Object.getOwnPropertyDescriptor(kind, "posAtStart")?.get;
    if (read) return read;
  }
  return undefined;
}

/**
 * The engine reads where the content of a view that took a new node starts
 * as it draws that content, adding up the sizes of the siblings before it;
 * a view that took one answers from its document's places (`start`) instead,
 * the engine's walk kept for where they don't know. A change of every line of
 * a long page in place — a turn into, a colour, their undo, the text of every
 * line emptied by someone else — had each line's drawing walk the lines
 * before it, the work growing with the square of the lines: 10,000 lines
 * turned into to-dos at CPU ×2 painted after 13.2 s, 10.5 s without the
 * walks, and their undo after 9.6 s, 7.2 s without (2026-12-12).
 */
function contentStartFromDocument(dom: object, spec: object, start: (node: PMNode) => number | undefined) {
  const drawing = (dom as { pmViewDesc?: EngineDrawing }).pmViewDesc;
  if (!drawing || drawing.spec !== spec || startsFromDocument.has(drawing)) return;
  const engine = engineContentStart(drawing);
  if (!engine) return;
  startsFromDocument.add(drawing);
  Object.defineProperty(drawing, "posAtStart", {
    configurable: true,
    get(this: EngineDrawing) {
      const at = start(this.node);
      return at === undefined ? engine.call(this) : at + this.border;
    },
  });
}

/**
 * A node view reads where it starts from its document's places (placeOf):
 * the engine walks along the view's siblings only before they are made, for
 * a node that stands in two places, and once the view has left. A change of
 * every block of a long page — a turn into, a colour or their undo over
 * 30,000 lines — had every view walk its siblings as it took its new node,
 * and again as it drew, some 20 s of its 30 at CPU ×1 (2026-12-10). A view
 * taking a new node reads that node's place, and so does the engine as it
 * draws the node's content (contentStartFromDocument).
 */
export function placedFromDocument(renderer: NodeViewRenderer): NodeViewRenderer {
  return (props) => {
    const enginePosition = props.getPos;
    let view: (ReturnType<NodeViewRenderer> & { node?: PMNode }) | null = null;
    let coming: PMNode | null = null, left = false;
    const start = (node: PMNode | null | undefined) => {
      const place = node && !left ? placeOf(props.editor.state.doc, node) : undefined;
      return place && place !== "twice" ? place.start : undefined;
    };
    const getPos = () => start(coming ?? view?.node) ?? enginePosition();
    const made: ReturnType<NodeViewRenderer> & { node?: PMNode } = renderer({ ...props, getPos });
    view = made;
    const update = made.update?.bind(made);
    if (update) {
      made.update = (node, decorations, innerDecorations) => {
        coming = node;
        let taken: boolean;
        try { taken = update(node, decorations, innerDecorations); } finally { coming = null; }
        // Taken, the engine draws its content next.
        if (taken && made.dom) contentStartFromDocument(made.dom, made, start);
        return taken;
      };
    }
    const destroy = made.destroy?.bind(made);
    made.destroy = () => { left = true; destroy?.(); };
    return made;
  };
}
