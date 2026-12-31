import type { Editor } from "@tiptap/core";
import { TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { imeComposing } from "./fieldKeyBoundary";
type SelectionRoot = Node & { getSelection?: () => Selection | null };
type Snapshot = { selection: Selection; anchorNode: Node; anchorOffset: number; focusNode: Node; focusOffset: number };
const snapshots = new WeakMap<Node, { value: Snapshot | null }>();

/** One DOM selection read for a synchronous React node-view commit. Tiptap
 * still moves its contentDOM and restores the saved endpoints itself. Each
 * engine transaction/focus change invalidates this short-lived read cache. */
export function nativeDomSelectionSnapshot(element: HTMLElement): Snapshot | null {
  // Content not yet in the page holds no selection, as Tiptap would find;
  // each such content is its own root, so it would read the selection anew
  // (2026-10-16: a long page's node views read it thousands of times as they
  // came in).
  if (!element.isConnected) return null;
  const root = element.getRootNode() as SelectionRoot & Partial<DocumentOrShadowRoot>;
  // Nor does content outside the editor in focus: reading the selection lays
  // the page out, so a page opening laid out what it had drawn so far again
  // at each node view it drew (2026-11-13: a page of three databases, 120 ms
  // at the first). An editor out of focus keeps no caret here to put back;
  // ProseMirror puts its selection back itself as it takes the focus.
  const active = root.activeElement;
  if (!active || active === element.ownerDocument.body || !active.contains(element)) return null;
  const cached = snapshots.get(root);
  if (cached) return cached.value;
  const selection = typeof root.getSelection === "function" ? root.getSelection() : element.ownerDocument.defaultView?.getSelection();
  const { anchorNode, anchorOffset, focusNode, focusOffset } = selection ?? {};
  const entry = { value: selection && anchorNode && focusNode
    ? { selection, anchorNode, anchorOffset: anchorOffset!, focusNode, focusOffset: focusOffset! } : null };
  snapshots.set(root, entry);
  queueMicrotask(() => { if (snapshots.get(root) === entry) snapshots.delete(root); });
  return entry.value;
}

const restoring = new Set<Snapshot>();

/**
 * Puts a selection a node view's contentDOM took with it back once, after
 * the React commit that moved it: a new line's block and its text each move
 * their contentDOM in, and each put the caret back at once, laying out the
 * page twice in an Enter's commit (2026-11-14: a 600-block page, 18 ms of
 * it at CPU ×2). The engine reads the browser's selection only after that
 * (its DOM observer puts its own back first: nativeTiptapDomRead's
 * keepsSelection), so then it is not set again.
 */
export function restoreNativeDomSelection(saved: Snapshot) {
  if (restoring.has(saved)) return;
  restoring.add(saved);
  queueMicrotask(() => {
    restoring.delete(saved);
    const { selection } = saved;
    if (selection.anchorNode === saved.anchorNode && selection.anchorOffset === saved.anchorOffset
      && selection.focusNode === saved.focusNode && selection.focusOffset === saved.focusOffset) return;
    try { selection.setBaseAndExtent(saved.anchorNode, saved.anchorOffset, saved.focusNode, saved.focusOffset); } catch { /* gone from the page */ }
  });
}

// A person's presses, drags, keys and typing, counted as they come; an editor
// that drew its own selection since the last of them has seen none newer of theirs.
let personActs = 0;
const drawnAt = new WeakMap<EditorView, number>();
if (typeof window !== "undefined") {
  const act = () => { personActs += 1; };
  for (const type of ["keydown", "pointerdown", "mousedown", "touchstart", "touchmove", "compositionstart", "beforeinput"]) {
    window.addEventListener(type, act, { capture: true, passive: true });
  }
  window.addEventListener("pointermove", (event) => { if (event.buttons) act(); }, { capture: true, passive: true });
}

/**
 * An editor has put its own selection on the page (a projection drawing
 * blocks moved or changed). Until the person next presses, keys or types, a
 * different selection the page shows there is a drawing's, not theirs: a
 * block drawn anew in another frame takes it with its content, to that
 * frame's start or the block beside.
 */
export function noteNativeDomSelectionDrawn(view: EditorView) { drawnAt.set(view, personActs); }

/**
 * Whether the selection the page shows in this editor may be where a drawing
 * left it rather than where the person has it: the editor drew its own since
 * the person last acted, or a node view's commit that moved it with its
 * contentDOM has yet to put it back (restoreNativeDomSelection). A projection
 * that read it then took it for the person's: a line ⌘⇧↓ moved kept its caret
 * at its start, or in the line after it, and the letters and keys that came
 * next went there (2026-12-09).
 */
export function nativeDomSelectionUnsettled(view: EditorView) { return drawnAt.get(view) === personActs || restoring.size > 0; }

/** Puts the browser's selection where its editor has it, a drawing having moved it (nativeDomSelectionUnsettled). */
export function putNativeDomSelectionBack(view: EditorView) {
  const { selection } = view.state, shown = view.dom.ownerDocument.getSelection();
  if (!(selection instanceof TextSelection) || !shown || imeComposing(view) || !view.hasFocus()) return;
  const anchor = view.domAtPos(selection.anchor), head = view.domAtPos(selection.head);
  if (shown.anchorNode === anchor.node && shown.anchorOffset === anchor.offset
    && shown.focusNode === head.node && shown.focusOffset === head.offset) return;
  try { shown.setBaseAndExtent(anchor.node, anchor.offset, head.node, head.offset); } catch { /* gone from the page */ }
}

export function invalidateNativeDomSelection(root: Node) { snapshots.delete(root); }

/** Whether the caret, or an end of what is chosen, stands in a line's text of the field that has the focus. */
export function caretStandsInLine() {
  const active = document.activeElement, at = document.getSelection()?.anchorNode;
  const line = (at instanceof Element ? at : at?.parentElement)?.closest("[data-rt-editable]");
  return Boolean(line && active instanceof HTMLElement && active.isContentEditable && active.contains(line));
}

/**
 * Takes the selection the browser shows into its editor now. A key moves the
 * caret or the chosen words at once but says so later, in a selectionchange:
 * a key on its heels acts where the editor last heard it was (2026-11-05:
 * Enter just after a click split the page's first line; 2026-11-09: ⌘K just
 * after three ⇧← linked a database cell's last letter alone).
 */
export function takeDomSelection(view: EditorView) {
  (view as unknown as { domObserver: { flush(): void } }).domObserver.flush();
}

/**
 * Takes the words just put in the field that has the focus into its editor now. The editor reads them a moment on, and a
 * field left in this same step may be gone by then, its owner saving what the editor knows.
 */
export function takeWordsPutIn() {
  const editor = (document.activeElement as { editor?: Editor } | null)?.editor;
  if (!editor?.view || editor.isDestroyed) return;
  (editor.view as unknown as { domObserver: { forceFlush(): void } }).domObserver.forceFlush();
  takeDomSelection(editor.view);
}
