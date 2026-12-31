import * as Y from "yjs";

// Block text lives in the page's collaborative document, one Y.Text per
// block. Splitting, joining and line breaks move the text with its marks in
// one transaction of this editor's own origin, which its undo tracks.

export const BLOCK_TEXT_ROOT_PREFIX = "block:";
/** The origin of this editor's own text changes. */
export const localEditorOrigin = Symbol("leafen-local-editor");

const undoManagers = new WeakMap<Y.Doc, Y.UndoManager>();

function blockText(document: Y.Doc, blockId: string) {
  return document.getText(BLOCK_TEXT_ROOT_PREFIX + blockId);
}

// Marks the change of the document that empties the texts of blocks going
// (removeBlockTexts, lib/serverCopiedWords.ts), for an editor to draw them once the blocks are gone
// (textsAfterLeavingBlocks).
export const leavingBlockTexts = Symbol("leafen-leaving-block-texts");

/** Runs a structural text change as its own undo step, apart from typing. */
function asUndoStep(document: Y.Doc, change: (transaction: Y.Transaction) => void) {
  const undo = undoManagers.get(document);
  undo?.stopCapturing();
  document.transact(change, localEditorOrigin);
  undo?.stopCapturing();
}

/** Replaces a range of a block's text, taking the marks before it. */
export function replaceBlockTextRange(document: Y.Doc, blockId: string, start: number, end: number, value: string) {
  const text = blockText(document, blockId);
  asUndoStep(document, () => {
    if (end > start) text.delete(start, end - start);
    if (value) text.insert(start, value);
  });
}

/** Removes a group's text as one local undo step, alongside its structure. */
export function removeBlockTexts(document: Y.Doc, blockIds: readonly string[]) {
  const texts = blockIds.map((id) => blockText(document, id)).filter((text) => text.length > 0);
  if (texts.length === 0) return;
  asUndoStep(document, (transaction) => {
    transaction.meta.set(leavingBlockTexts, true);
    for (const text of texts) text.delete(0, text.length);
  });
}

/**
 * An editor draws the texts a change empties as their blocks go
 * (removeBlockTexts) once the blocks are gone. Given each change of the
 * document, the returned function holds such a change's texts and says so
 * (the editor draws any other change's at once); it draws them (`draw`) as
 * the task that made the change ends. The page draws the blocks gone in that
 * same task, so the lines gone have nothing left to draw, and a line still
 * there — a synced copy of one, or one whose going waits — takes its text
 * then. Drawn as they came, every line of 10,000 chosen and deleted was
 * emptied and drawn again first, each line's view counting the lines before
 * it, before any line went: the Delete's first paint 4.1–4.7 s at CPU ×2
 * with a NAS-class server, 1.9 s held (2026-12-12).
 */
export function textsAfterLeavingBlocks(draw: (types: ReadonlySet<unknown>) => void) {
  let held: Set<unknown> | null = null;
  return (transaction: Y.Transaction, types: ReadonlySet<unknown>) => {
    if (!transaction.meta.get(leavingBlockTexts)) return false;
    if (!held) {
      held = new Set();
      queueMicrotask(() => { const waiting = held; held = null; if (waiting) draw(waiting); });
    }
    for (const type of types) held.add(type);
    return true;
  };
}

/** The origin of words taken back as the server refused their change (blockChangesRefused.ts): no step of the page's history, and sent as what is written here. */
export const refusedWordsOrigin = Symbol("leafen-refused-words");

const typingOver = new WeakSet<Y.Doc>();

/**
 * Writes the letters typed over chosen lines apart from what the lines' going
 * wrote, as an undo item of their own in the same step: the server refusing
 * that, the lines come back and the letters stay (refusedBlockSteps.ts).
 */
export function writeTypedOver(document: Y.Doc, change: () => void) {
  undoManagers.get(document)?.stopCapturing();
  typingOver.add(document);
  try { document.transact(change, localEditorOrigin); } finally { typingOver.delete(document); }
}

/** Whether what is being written are such letters. */
export function writesTypedOver(document: Y.Doc) {
  return typingOver.has(document);
}

/**
 * How long after the first key of a run what is typed still goes back with it, one Undo: typed on and on, words come
 * off a few letters at a time, as the lines quick keys make do (KEY_LINES_JOIN_MS) and a name typed (nameRunSteps).
 * Counted from the last key, a paragraph typed without a pause went whole at one ⌘Z.
 */
export const TEXT_UNDO_CAPTURE_MS = 700;

/** The undo of this editor's own text changes in a page document. */
export function blockTextUndoManager(document: Y.Doc) {
  let manager = undoManagers.get(document);
  if (!manager) {
    manager = new Y.UndoManager(document, {
      trackedOrigins: new Set([localEditorOrigin]), captureTimeout: TEXT_UNDO_CAPTURE_MS,
      captureTransaction: transaction => transaction.changedParentTypes.size > 0,
    });
    undoManagers.set(document, manager);
    // Yjs counts from the last change it took; a run is counted from its first.
    const counted = manager;
    let since = 0;
    counted.on("stack-item-added", ({ type }: { type: "undo" | "redo" }) => { if (type === "undo") since = counted.lastChange; });
    counted.on("stack-item-updated", ({ type }: { type: "undo" | "redo" }) => { if (type === "undo" && counted.lastChange) counted.lastChange = since; });
  }
  return manager;
}

/**
 * The next typed change goes into the step of the last, however long ago its run began: one of the composition the last
 * was of, a syllable still being put together, which half taken back would leave a letter no one typed.
 */
export function goOnWithTextRun(document: Y.Doc) {
  const manager = undoManagers.get(document);
  if (manager?.lastChange) manager.lastChange = Date.now();
}
