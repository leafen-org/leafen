import type * as Y from "yjs";
import { BLOCK_TEXT_ROOT_PREFIX, localEditorOrigin } from "./blockTextEditing";
import { keptBlockTextComing } from "./blockTextKept";
import { writeRichTextToYText, yTextToRichText } from "./collaborationCrdtCodec";
import { applyTextOperationToSpans, createTextOperation } from "./textOperations";
import type { TextSpan } from "./types";

// The longest a line's text is shown ahead of its collaborative text: the
// page's room out of reach meanwhile, the line shows what the room holds.
const AHEAD_LIMIT_MS = 30_000;

// By page document, the text each block's line shows while its own is not
// there (showBlockTextAhead): `shown`, the words it came back with, and
// `spans`, those with what was typed into them since (`typed`); `leaving`
// while the text the move takes is still in the line; `joins` once what was
// typed may be written into the line's own text as it comes; `stop` lets go
// of the line's text.
type Ahead = { shown: TextSpan[]; spans: TextSpan[]; leaving: boolean; typed: boolean; joins: boolean; stop(): void };
const ahead = new WeakMap<Y.Doc, Map<string, Ahead>>();

const textOf = (document: Y.Doc, blockId: string) => document.getText(BLOCK_TEXT_ROOT_PREFIX + blockId);

type TextReads = { spans: WeakMap<object, TextSpan[]>; changing: boolean };
const reads = new WeakMap<Y.Doc, TextReads>();

/**
 * A text's spans, the same ones while it stays as it was: the page's lines
 * are drawn again from them after each change of its blocks, and the
 * engine keeps a line's drawing whose block and spans are the ones it was
 * drawn from (nativeTiptapBlocks). Read anew each time, every line of a
 * long page was made again for each Enter (2026-11-14). A text's spans go
 * as a change to it is told, and while the page's changes are being made
 * and told, a text is read as it is, not kept.
 */
function ownRichText(document: Y.Doc, text: Y.Text): TextSpan[] {
  let kept = reads.get(document);
  if (!kept) {
    const made: TextReads = { spans: new WeakMap(), changing: false };
    document.on("beforeAllTransactions", () => { made.changing = true; });
    document.on("beforeObserverCalls", (transaction: Y.Transaction) => {
      for (const type of transaction.changed.keys()) made.spans.delete(type);
      for (const type of transaction.changedParentTypes.keys()) made.spans.delete(type);
    });
    document.on("afterAllTransactions", () => { made.changing = false; });
    reads.set(document, kept = made);
  }
  if (kept.changing || document._transaction) return yTextToRichText(text) ?? [];
  const found = kept.spans.get(text);
  if (found) return found;
  const spans = yTextToRichText(text) ?? [];
  kept.spans.set(text, spans);
  return spans;
}

/**
 * The text a block's line shows: its collaborative text, or, while that is
 * empty, the text shown ahead of it (showBlockTextAhead), which its own text
 * ends once it has come: emptied later, the line is empty. The text a move
 * takes, still in the line as it is shown ahead, is not one that came. What
 * was typed into a line coming back shows till it is written into the line's
 * own text (typeIntoTextAhead).
 */
export function blockRichText(document: Y.Doc, blockId: string): TextSpan[] {
  const own = ownRichText(document, textOf(document, blockId));
  const shown = ahead.get(document)?.get(blockId);
  if (shown?.typed) return shown.spans;
  if (own.length) {
    if (shown && !shown.leaving && shown.joins) end(document, blockId, shown);
    return own;
  }
  return shown?.spans ?? own;
}

/** A block's own collaborative text, as the page's document holds it. */
export function blockOwnText(document: Y.Doc, blockId: string): Y.Text {
  return textOf(document, blockId);
}

/**
 * Reads lines' texts by the texts themselves, for one walk through a page:
 * the spans blockRichText last read of a text, while it stays as it was then
 * and no line of the page shows a text ahead of its own; undefined where the
 * line is to be read by its name (blockRichText). Asking the document for
 * each line's text by its name took a page of 30,000 lines some 10 ms at
 * each change of its blocks, when one of them had changed.
 */
export function blockTextsAsRead(document: Y.Doc): (text: Y.Text) => TextSpan[] | undefined {
  const kept = reads.get(document);
  if (!kept || kept.changing || document._transaction || ahead.get(document)?.size) return () => undefined;
  return (text) => kept.spans.get(text);
}

/**
 * What is typed into a line coming back (showBlockTextAhead) while its own
 * text is not there: the words the line shows, nothing written yet, and
 * written into its own text once that is back — the characters a move kept
 * put back first (blockTextKept.ts) — as a change of its own at the place it
 * was typed (joinTyped). Written into the text the move was taking away, or
 * into the line while it stood empty, the line's words came back twice or the
 * letter went before them, and so were saved (2026-11-30, NAS condition, CPU
 * ×2: "two1two1X", "Xtwo1" after ⌘⇧P, ⌘Z and a letter at the line's end,
 * where "oneX" was meant). Whether the line took
 * them so; once its own text is back and joined it takes what is typed itself.
 */
export function typeIntoTextAhead(document: Y.Doc, blockId: string, spans: TextSpan[]) {
  const entry = ahead.get(document)?.get(blockId);
  if (!entry) return false;
  if (!entry.typed && !entry.leaving && entry.joins && textOf(document, blockId).length) {
    end(document, blockId, entry);
    return false;
  }
  entry.spans = spans;
  entry.typed = true;
  queueMicrotask(() => joinTyped(document, blockId, entry));
  return true;
}

/** Whether a line shows text ahead of its own, which what is typed in it goes to (typeIntoTextAhead). */
export function showsTextAhead(document: Y.Doc, blockId: string) {
  return ahead.get(document)?.has(blockId) ?? false;
}

/** Each block's text as the page holds it now, for showBlockTextAhead later; empty lines left out. */
export function blockTextsNow(document: Y.Doc, blockIds: Iterable<string>): Map<string, TextSpan[]> {
  const texts = new Map<string, TextSpan[]>();
  for (const id of blockIds) {
    const spans = blockRichText(document, id);
    if (spans.length) texts.set(id, spans);
  }
  return texts;
}

/** Ends a line's text shown ahead, letting go of its text. */
function end(document: Y.Doc, blockId: string, entry: Ahead) {
  const held = ahead.get(document);
  if (held?.get(blockId) === entry) held.delete(blockId);
  entry.stop();
}

/**
 * Writes what was typed into a line coming back into its own text, once that
 * is back — the characters kept for it put back first (keptBlockTextComing) —
 * or, `now`, into what it holds then: the change typed, from the words it came
 * back with to those shown, made on its own words at the place it was typed
 * (applyTextOperationToSpans), as the editor's own typing, one ⌘Z of its own.
 */
function joinTyped(document: Y.Doc, blockId: string, entry: Ahead, now = false) {
  if (ahead.get(document)?.get(blockId) !== entry || !entry.typed) return;
  const text = textOf(document, blockId);
  if (!now) {
    if (!entry.joins || entry.leaving || !text.length) return;
    const coming = keptBlockTextComing(document, blockId);
    if (coming) { void coming.then(() => joinTyped(document, blockId, entry)); return; }
  }
  end(document, blockId, entry);
  const own = yTextToRichText(text) ?? [];
  let next = entry.spans;
  try {
    const change = createTextOperation(entry.shown, entry.spans);
    if (!change) next = own;
    else if (own.length) next = applyTextOperationToSpans(own, change) ?? entry.spans;
  } catch {
    next = entry.spans;
  }
  if (next !== own) document.transact(() => writeRichTextToYText(text, next), localEditorOrigin);
}

/**
 * Follows a line's text while it is shown ahead, till it ends. The text a move
 * takes, still in the line: the room taking it away leaves the text shown
 * ahead till the text that comes back; any other change of it — the room's
 * that leaves words in it — is the line's own text, as is the text come back:
 * shown as it is, or what was typed written into it (joinTyped). Let go of
 * once: yjs says in the console when a listener no longer there is let go.
 */
function follow(document: Y.Doc, blockId: string, entry: Ahead) {
  const text = textOf(document, blockId);
  let following = true;
  entry.stop = () => {
    if (!following) return;
    following = false;
    text.unobserve(heard);
  };
  const heard = (event: Y.YTextEvent) => {
    if (ahead.get(document)?.get(blockId) !== entry) { entry.stop(); return; }
    if (entry.leaving) {
      entry.leaving = false;
      if (!event.transaction.local && text.length === 0) return;
    }
    if (!text.length) return;
    // After the change that brought it is over: the characters kept for it go back in after it (blockTextKept.ts).
    if (entry.typed) queueMicrotask(() => joinTyped(document, blockId, entry));
    else if (entry.joins) end(document, blockId, entry);
  };
  text.observe(heard);
}

/**
 * Lines whose text the server is bringing back into the page — blocks a ⌘Z
 * takes back from the page they were moved to — shown with that text at the
 * press (a press answers on the next frame; the
 * server moves a block's text with it, so drawn back before its text came,
 * the line stood empty some 300 ms on a NAS-class server). A line's own text
 * takes its place as it comes; the rest goes at the returned release, or
 * after AHEAD_LIMIT_MS. Only the screen shows it: nothing is written but what
 * is typed into a line meanwhile (typeIntoTextAhead), into its own text once
 * that is back and, given `joinAfter`, no sooner than it settles — the step
 * that brings the line back done (a step of the page's history taking a line
 * made a page back to a line goes with nothing typed after it); released,
 * into what the line holds then. `staying`, the lines' text never left with the
 * move (lines made a database's rows, the row their own page): what is typed
 * is held the same, its own text there all along.
 *
 * A line whose text the move takes is still here when the room hasn't told
 * this page yet that it left (a ⌘Z right after the move): that text is not
 * the one coming back, and the line keeps the text shown ahead through the
 * room's taking it away, till the text that comes back (otherwise
 * a line drawn back with its words stood empty 0.3–0.9 s, NAS, CPU ×2, for
 * "/페이지 위치:" then ⌘Z at once in 18 of 28 tries and ⌘⇧P then ⌘Z in 4 of
 * 5). Typed into meanwhile, it keeps what is typed too (typeIntoTextAhead).
 */
export function showBlockTextAhead(document: Y.Doc, texts: ReadonlyMap<string, TextSpan[]>,
  { joinAfter, staying = false }: { joinAfter?: Promise<unknown>; staying?: boolean } = {}): () => void {
  if (!texts.size) return () => undefined;
  const held = ahead.get(document) ?? new Map<string, Ahead>();
  ahead.set(document, held);
  const shown = new Map<string, Ahead>();
  for (const [id, spans] of texts) {
    // Shown ahead already, by a step before this one: what was typed into it goes in now.
    const before = held.get(id);
    if (before?.typed) joinTyped(document, id, before, true);
    else if (before) end(document, id, before);
    const leaving = !staying && textOf(document, id).length > 0;
    const entry: Ahead = { shown: spans, spans, leaving, typed: false, joins: !joinAfter, stop: () => undefined };
    held.set(id, entry);
    shown.set(id, entry);
    follow(document, id, entry);
  }
  void joinAfter?.then(() => {
    for (const [id, entry] of shown) {
      if (held.get(id) !== entry) continue;
      entry.joins = true;
      if (entry.typed) joinTyped(document, id, entry);
      else if (!entry.leaving && textOf(document, id).length) end(document, id, entry);
    }
  });
  let released = false;
  const release = () => {
    if (released) return;
    released = true;
    window.clearTimeout(limit);
    for (const [id, entry] of shown) {
      if (held.get(id) !== entry) continue;
      if (entry.typed) joinTyped(document, id, entry, true);
      else end(document, id, entry);
    }
  };
  const limit = window.setTimeout(release, AHEAD_LIMIT_MS);
  return release;
}
