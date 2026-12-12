import type * as Y from "yjs";
import { UndoManager } from "yjs";
import { WebsocketProvider } from "y-websocket";
import { BLOCK_TEXT_ROOT_PREFIX, blockTextUndoManager } from "./blockTextEditing";

// A move takes each line's text out of the page's collaborative document with
// the block, and taken back the server writes it again as new characters: this
// editor's undo of what was typed in the line before then found nothing to
// take back (after "/페이지 위치" and its ⌘Z the next ⌘Z left the typed
// words). Kept here from before the
// move, once a line's text is back the server's copy goes and the characters
// it was typed with come back in its place, in one change of the document, so
// the undo from before the move works again. Only the editor that moved the
// lines does it, once; a line changed meanwhile stays as the server wrote it.

// How long a step waits for the lines' text to come back before it goes on.
const RETURN_WAIT_MS = 5_000;
// Text still in the document this long after it was kept never left with the
// move it was kept for (refused): it is kept no longer, so a later move made
// elsewhere and taken back there isn't put back a second time from here.
const LEAVE_WITHIN_MS = 120_000;

// `away` while the characters it was kept for have all left and nothing has put them back yet.
type Kept = { stop(): void; back: Promise<void>; away(): boolean };

// By page document, each block's text being kept.
const keeping = new WeakMap<Y.Doc, Map<string, Kept>>();

/** Waits for the kept text of these blocks (all kept, given none) to be back, at most RETURN_WAIT_MS; the rest come back when they do. */
export type KeptBlockTextsBack = (blockIds?: readonly string[]) => Promise<void>;

/** Whether this editor's undo or redo holds any of the text's characters. */
function typedHere(document: Y.Doc, text: Y.Text) {
  const manager = blockTextUndoManager(document);
  const steps = [...manager.undoStack, ...manager.redoStack].flatMap((step) => [step.insertions, step.deletions]);
  for (let item = text._start; item; item = item.right) {
    const { client, clock } = item.id, end = clock + item.length;
    if (steps.some((step) => step.clients.get(client)?.some((run) => run.clock < end && clock < run.clock + run.len))) return true;
  }
  return false;
}

/** A text's spans with their marks, the same words for the same text however its attributes are ordered. */
const wordsOf = (text: Y.Text) => JSON.stringify(text.toDelta(), (_key, value: unknown) => value && typeof value === "object" && !Array.isArray(value)
  ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => a < b ? -1 : 1)) : value);

function keepText(text: Y.Text): Kept {
  const words = wordsOf(text);
  const typed: NonNullable<Y.Text["_start"]>[] = [];
  for (let item = text._start; item; item = item.right) if (!item.deleted && item.countable) typed.push(item);
  // What the room brings of this text from here on, the server's removal of it
  // first: its own undo puts those characters back where they stood.
  const fromRoom = new UndoManager(text, { trackedOrigins: new Set([WebsocketProvider]), captureTimeout: Number.MAX_SAFE_INTEGER });
  let done = () => {};
  const back = new Promise<void>((resolve) => { done = resolve; });
  // Let go of once, however many ways come to it: putting the text back is a
  // change of it heard here too, its check still waiting as this one stops,
  // and a later move of the same line stops what was kept for the last one —
  // let go of again, it took away a listener no longer there, and yjs said so
  // in the console after a move's ⌘Z had put the text back.
  let holding = true;
  const stop = () => {
    if (!holding) return;
    holding = false;
    window.clearTimeout(leaving);
    text.unobserve(heard);
    fromRoom.destroy();
    done();
  };
  const returned = () => {
    if (!holding || !text.length || !typed.every((item) => item.deleted)) return;
    // Changed meanwhile, what it holds now stays.
    if (wordsOf(text) === words) fromRoom.undo();
    stop();
  };
  const leaving = window.setTimeout(() => { if (!typed.every((item) => item.deleted)) stop(); }, LEAVE_WITHIN_MS);
  // After the change that brought it is over, so its undo holds that change too.
  const heard = () => queueMicrotask(returned);
  text.observe(heard);
  return { stop, back, away: () => holding && typed.every((item) => item.deleted) };
}

/**
 * The kept text of a block that has left with a move and is to be put back
 * (keepBlockTexts): settles once it is back, or let go of; null when none is
 * on its way — what is typed into the line meanwhile is written after it
 * (blockTextAhead.ts typeIntoTextAhead), or the text, changed, stayed as the
 * server wrote it, and the undo of the typing before the move found nothing.
 */
export function keptBlockTextComing(document: Y.Doc, blockId: string): Promise<void> | null {
  const kept = keeping.get(document)?.get(blockId);
  return kept?.away() ? kept.back : null;
}

/**
 * Keeps the text of blocks about to leave this page's document, those whose
 * characters this editor's undo holds; null when there are none.
 */
export function keepBlockTexts(document: Y.Doc | null | undefined, blockIds: readonly string[]): KeptBlockTextsBack | null {
  if (!document) return null;
  const held = keeping.get(document) ?? new Map<string, Kept>();
  keeping.set(document, held);
  const mine = new Map<string, Kept>();
  for (const id of blockIds) {
    const text = document.getText(BLOCK_TEXT_ROOT_PREFIX + id);
    if (!text.length || !typedHere(document, text)) continue;
    held.get(id)?.stop();
    const kept = keepText(text);
    held.set(id, kept);
    mine.set(id, kept);
    // Let go of, it is no longer held for this line.
    void kept.back.then(() => { if (held.get(id) === kept) held.delete(id); });
  }
  if (!mine.size) return null;
  return (ids = [...mine.keys()]) => {
    const awaited = ids.flatMap((id) => mine.get(id)?.back ?? []);
    if (!awaited.length) return Promise.resolve();
    return new Promise<void>((resolve) => {
      const limit = window.setTimeout(resolve, RETURN_WAIT_MS);
      void Promise.all(awaited).then(() => { window.clearTimeout(limit); resolve(); });
    });
  };
}
