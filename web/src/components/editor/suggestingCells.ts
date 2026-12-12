import { TextSelection, type EditorState } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import type { TextSpan } from "@/lib/types";
import { pressMark } from "@/lib/ownSuggestionEvents";
import { nativeProjectionMeta, projectedBlocks } from "./nativeTiptapBinding";
import { fragmentToNativeRichText, nativeRichTextToFragment, pmOffsetAt } from "./nativeTiptapInline";
import { nativeTiptapSelectionContext } from "./nativeTiptapSelectionContext";
import { nativeTiptapTextFields } from "./nativeTiptapTextFields";
import type { SuggestedEdit, SuggestedReceipt } from "./suggestingMode";
import type { SuggestingOp } from "./suggestingHistory";

/**
 * Suggesting in a simple table's cell (letters typed in a cell stand blue in
 * it with a card "추가: “zz”" beside it, letters Backspace took stand struck
 * with "삭제: “ho”"). A cell's words are its row's, not a
 * collaborative text, so each edit goes to the page's suggestion route
 * naming the cell (`field`), with the cell's words as they are as its
 * expected text (page_suggestion_cells.go). The cell shows each edit at once
 * as the route makes it — typed letters suggested in after the letters they
 * take the place of, standing letters taken out struck where they stood, the
 * person's own suggested letters gone, anyone else's and letters already
 * struck kept — so the next edit counts the words the server will hold;
 * edits go in order, and the page is drawn again from what it holds once
 * none waits. Typed over a selection, the new letters stand after the struck
 * ones with the caret after them in a cell (a block's text puts them
 * before, nativeTiptapSuggestedDraft.ts); one letter typed over words that
 * hold it keeps the first of them standing among the struck ones, the caret
 * just after the last struck one (keptCharacter).
 */

const FORMATTING = ["bold", "italic", "underline", "strikethrough", "code", "color", "background", "link"] as const;
const MENTION = ["mention", "userId", "pageId", "date", "dateEnd", "dateTimeZone", "dateReminder", "dateFormat", "dateTimeFormat"] as const;
/** A transaction's meta: words pasted into a cell, which keep none of the words they go over (keptCharacter). */
export const CELL_PASTE = "suggestingCellPaste";
// How many frames the page waits for its blocks to hold what was suggested in a cell before drawing it again.
const LAND_FRAMES = 60;

/** The cell the selection is in, with its row, its place in the row and its words. */
export function suggestingCellAt(state: EditorState) {
  const value = nativeTiptapSelectionContext(state);
  return value && typeof value.field === "number" ? { ...value, cell: value.field } : null;
}

const atom = (span: TextSpan) => Boolean(span.mention || span.equation || span.template);
const textOf = (spans: readonly TextSpan[]) => spans.map(span => span.text).join("");

/** A cell's spans between two offsets of its words. */
function sliceSpans(spans: readonly TextSpan[], from: number, to: number) {
  const result: TextSpan[] = [];
  let at = 0;
  for (const span of spans) {
    const start = at, end = at + span.text.length;
    at = end;
    if (end <= from || start >= to) continue;
    result.push(start >= from && end <= to ? { ...span } : { ...span, text: span.text.slice(Math.max(from, start) - start, Math.min(to, end) - start) });
  }
  return result;
}

/** Whether an offset of a cell's words falls inside an atom, which is one piece. */
function insideAtom(spans: readonly TextSpan[], offset: number) {
  let at = 0;
  for (const span of spans) {
    const end = at + span.text.length;
    if (atom(span) && offset > at && offset < end) return true;
    at = end;
  }
  return false;
}

/**
 * What changed between a cell's words before and after an edit: from
 * `start`, the words before up to `end` gave way to `inserted`. Letters the
 * same on both sides of what was typed or taken sit at the caret, as a
 * block's text reads them (nativeTiptapSuggestedDraft.ts), and typing over
 * a selection replaces it whole.
 */
function changeOf(before: string, after: string, selected: { start: number; end: number; caret: number }) {
  if (selected.start < selected.end) {
    const head = before.slice(0, selected.start), tail = before.slice(selected.end);
    if (after.length >= head.length + tail.length && after.startsWith(head) && after.endsWith(tail)) {
      return { start: selected.start, end: selected.end, inserted: after.length - tail.length - selected.start };
    }
  }
  let start = 0, endBefore = before.length, endAfter = after.length;
  while (start < Math.min(before.length, after.length) && before[start] === after[start]) start++;
  while (endBefore > 0 && endAfter > 0 && before[endBefore - 1] === after[endAfter - 1]) { endBefore--; endAfter--; }
  if (Math.min(endBefore, endAfter) < start) {
    const at = Math.min(selected.start, selected.caret);
    if (at >= Math.min(endBefore, endAfter) && at <= start) start = at;
    endBefore = start + Math.max(0, before.length - after.length);
    endAfter = start + Math.max(0, after.length - before.length);
  }
  return { start, end: endBefore, inserted: endAfter - start };
}

/**
 * Where one character typed over a cell's words is the first standing one of
 * them that is the same, as an offset range of the words taken: the cell
 * keeps it (page_suggestion_cell_kept.go — "o" over "echo
 * foxtrot" strikes "ech" and " foxtrot" round it). Null for none, and for
 * more than one character at once; pasted words keep none (CELL_PASTE).
 */
function keptCharacter(removed: readonly TextSpan[], typed: readonly TextSpan[]) {
  const character = textOf(typed);
  if (typed.length !== 1 || atom(typed[0]!) || Array.from(character).length !== 1) return null;
  let at = 0;
  for (const span of removed) {
    const index = span.suggestion || atom(span) ? -1 : span.text.indexOf(character);
    if (index >= 0) return { from: at + index, to: at + index + character.length };
    at += span.text.length;
  }
  return null;
}

/** A span's formatting and mention, as a suggestion of new words carries them. */
function marksOf(span: TextSpan) {
  const marks: Record<string, boolean | string> = {};
  for (const key of [...FORMATTING, ...MENTION]) {
    const value = span[key as keyof TextSpan];
    if (value === true || typeof value === "string" && value) marks[key] = value;
  }
  return marks;
}

/** New words in pieces of one formatting each, as one suggestion of each is sent. */
function typedPieces(spans: readonly TextSpan[]) {
  const pieces: TextSpan[] = [];
  for (const span of spans) {
    const last = pieces.at(-1);
    if (last && !atom(last) && !atom(span) && JSON.stringify(marksOf(last)) === JSON.stringify(marksOf(span))) last.text += span.text;
    else pieces.push({ ...span });
  }
  return pieces;
}

type CellChange = { start: number; end: number; inserted: number };

export function createSuggestingCells(options: {
  view(): EditorView | null;
  active(): boolean;
  suggest(edit: SuggestedEdit): Promise<SuggestedReceipt | void>;
  /** Whether a suggestion is the person's own open one (SuggestingMode.own). */
  own(suggestionId: string): boolean;
  /** A row's cell's words as the page's blocks hold them now. */
  held(rowId: string, cell: number): string | null;
  reread(): Promise<unknown>;
  record(key: string, ops: SuggestingOp[]): void;
  takeBack(suggestionId: string): Promise<boolean>;
  /** Nothing waits in the cells: the page may be drawn again, the caret put back here. */
  settled(caret: { rowId: string; cell: number; offset: number } | null): void;
}) {
  const refused = new Set<string>(), touched = new Set<string>();
  // Suggestions this page made in its cells: the person's own, which their deleting takes out.
  const made = new Set<string>();
  let flight: Promise<void> = Promise.resolve();
  let pending = 0, drawing = false, frame = 0, tokens = 0;
  // A change a menu made, told rather than read from the words (`mention`).
  let told: CellChange | null = null;
  const own = (id: string | undefined) => !!id && (made.has(id) || options.own(id));
  const keyOf = (rowId: string, cell: number) => `${rowId}:${cell}`;
  const cellFields = (view: EditorView) => nativeTiptapTextFields(projectedBlocks(view.state.doc)).filter(field => typeof field.field === "number");

  /** Where the caret is in a cell, an offset of its words, to put it back once the page is drawn again. */
  function caretNow() {
    const view = options.view();
    const here = view ? suggestingCellAt(view.state) : null;
    return here ? { rowId: here.block.nativeId, cell: here.cell, offset: here.start } : null;
  }

  // Once nothing waits, the page is drawn again when its blocks hold what the cells show (or after a while).
  function settle() {
    if (pending || drawing) return;
    drawing = true;
    void options.reread().catch(() => undefined).then(() => {
      let tries = LAND_FRAMES;
      const land = () => {
        frame = 0;
        const view = options.view();
        if (pending || !view) { drawing = false; return; }
        const fields = cellFields(view);
        const waiting = [...touched].some(key => {
          if (refused.has(key)) return false;
          const field = fields.find(candidate => keyOf(candidate.block.nativeId, candidate.field as number) === key);
          return !!field && options.held(field.block.nativeId, field.field as number) !== textOf(fragmentToNativeRichText(field.node.content));
        });
        if (waiting && --tries > 0 && options.active()) { frame = requestAnimationFrame(land); return; }
        drawing = false; touched.clear(); refused.clear();
        options.settled(caretNow());
      };
      land();
    });
  }

  function send(key: string, edits: SuggestedEdit[]) {
    pending++; touched.add(key);
    flight = flight.then(async () => {
      for (const edit of edits) {
        if (refused.has(key) || !options.active()) return;
        try {
          const receipt = await options.suggest(edit);
          if (receipt) {
            made.add(receipt.id);
            // Its undo takes back the suggestion an edit started; the edits that grew it go with it.
            if (receipt.started) options.record(key, [{ type: "thread", id: receipt.id }]);
          }
        } catch {
          // Refused, the edits after it counted words the server doesn't hold: the cell is drawn as it holds them.
          refused.add(key);
        }
      }
    }).finally(() => { pending--; settle(); });
  }

  /**
   * An edit in a cell, from `before` to `after` (the transaction PM applied),
   * `key` the key that took letters out: suggested through the route, and
   * shown at once as the route makes it.
   */
  function propose(before: EditorState, after: EditorState, key: "backspace" | "delete" | null, pasted = false) {
    const first = suggestingCellAt(before), last = suggestingCellAt(after), view = options.view(), menu = told;
    told = null;
    if (!first || !last || !view || first.block.id !== last.block.id || first.cell !== last.cell || first.text === last.text) return;
    const rowId = first.block.nativeId, queueKey = keyOf(rowId, first.cell);
    // A menu's change holds when the words after are the words before with it made.
    const fits = menu && first.text.slice(0, menu.start) + last.text.slice(menu.start, menu.start + menu.inserted) + first.text.slice(menu.end) === last.text;
    const { start, end, inserted } = fits ? menu : changeOf(first.text, last.text, { start: first.start, end: first.end, caret: last.start });
    // An edit that cuts an atom isn't one a suggestion makes: the cell is drawn as the page holds it.
    if (insideAtom(first.rich, start) || insideAtom(first.rich, end) || insideAtom(last.rich, start + inserted)) {
      touched.add(queueKey); pending++; queueMicrotask(() => { pending--; settle(); });
      return;
    }
    // A token for the new words till the route names their suggestion.
    const token = `pending-${(++tokens).toString(36)}`;
    made.add(token);
    const removed = sliceSpans(first.rich, start, end);
    // One character typed over words holding it keeps the first: the words round it struck, nothing put in.
    const keep = pasted ? null : keptCharacter(removed, sliceSpans(last.rich, start, start + inserted));
    const typed = keep ? [] : sliceSpans(last.rich, start, start + inserted).map(span => ({ ...span, suggestion: "insert" as const, suggestionId: token }));
    // Standing words go struck; one's own suggested words go; anyone else's, and words already struck, stay as they are.
    const strike = (spans: readonly TextSpan[]) => spans.flatMap(span => !span.suggestion ? [{ ...span, suggestion: "delete" as const, suggestionId: token }]
      : span.suggestion === "insert" && own(span.suggestionId) ? [] : [span]);
    const struckBefore = keep ? strike(sliceSpans(removed, 0, keep.from)) : [], struckAfter = keep ? strike(sliceSpans(removed, keep.to, end - start)) : [];
    const kept = keep ? [...struckBefore, ...sliceSpans(removed, keep.from, keep.to), ...struckAfter] : strike(removed);
    const head = sliceSpans(first.rich, 0, start), tail = sliceSpans(first.rich, end, first.text.length);
    const field = cellFields(view).find(candidate => candidate.block.id === last.block.id && candidate.field === last.cell);
    if (field) {
      // After the struck words and the new ones after them; with a character kept, just after the last struck
      // ones, before it when it was the last (page_suggestion_cell_kept.go: "hote̶imal").
      const caret = keep && !textOf(struckAfter) ? start + textOf(struckBefore).length
        : start + (inserted || key === "delete" ? textOf(kept).length : 0) + textOf(typed).length;
      const tr = view.state.tr.replaceWith(field.contentFrom, field.contentFrom + field.node.content.size,
        nativeRichTextToFragment([...head, ...kept, ...typed, ...tail], view.state.schema));
      // The cell's node stands just before its words.
      const cellNode = tr.doc.nodeAt(field.contentFrom - 1);
      view.dispatch(tr.setSelection(TextSelection.create(tr.doc, field.contentFrom + (cellNode ? pmOffsetAt(cellNode.content, caret) : 0)))
        .setMeta(nativeProjectionMeta, true).setMeta("addToHistory", false));
    }
    const changes = !!inserted || removed.some(span => !span.suggestion || span.suggestion === "insert" && own(span.suggestionId));
    if (!changes) return;
    // One suggestion a formatting: the first in place of the words taken, the rest after it, all after the struck words.
    // Its card opens as a line's does, unless a press came since (ownSuggestionEvents.ts).
    const base = { blockId: rowId, field: `cell:${first.cell}`, askedAtPress: pressMark() };
    const edits: SuggestedEdit[] = [];
    let typedSoFar = "";
    for (const piece of typedPieces(sliceSpans(last.rich, start, start + inserted))) {
      const expectedText = textOf(head) + (edits.length ? textOf(kept) + typedSoFar : textOf(removed)) + textOf(tail);
      edits.push(!edits.length && end > start
        ? { ...base, kind: "replace", offset: start, length: end - start, text: piece.text, marks: marksOf(piece), expectedText, ...pasted ? { pasted } : {} }
        : { ...base, kind: "insert", offset: start + textOf(kept).length + typedSoFar.length, text: piece.text, marks: marksOf(piece), expectedText });
      typedSoFar += piece.text;
    }
    if (!edits.length) edits.push({ ...base, kind: "delete", offset: start, length: end - start, expectedText: first.text });
    send(queueKey, edits);
  }

  /** Takes back the suggestions an undo step in a cell started; none is made again. */
  async function replay(ops: readonly SuggestingOp[]) {
    for (const op of ops) if (op.type === "thread" && !await options.takeBack(op.id)) return null;
    settle();
    return [] as SuggestingOp[];
  }

  /**
   * A mention "@" picked in a cell while suggesting, in place of the words
   * it was picked with, as a block's text takes one (nativeTiptapSuggestions
   * `mention`): the cell takes it as typed, its change told.
   */
  function mention(rowId: string, cell: number, start: number, end: number, spans: readonly TextSpan[]) {
    const view = options.view(), field = view && cellFields(view).find(candidate => candidate.block.nativeId === rowId && candidate.field === cell);
    if (!view || !field) return false;
    told = { start, end, inserted: textOf(spans).length };
    view.dispatch(view.state.tr.replaceWith(field.contentFrom + pmOffsetAt(field.node.content, start),
      field.contentFrom + pmOffsetAt(field.node.content, end), nativeRichTextToFragment(spans, view.state.schema)));
    return true;
  }

  return {
    propose, replay, mention,
    busy: () => pending > 0 || drawing,
    /** Whether an undo step's key is a cell's (send). */
    owns: (key: string) => /:\d+$/u.test(key),
    dispose() { if (frame) cancelAnimationFrame(frame); touched.clear(); refused.clear(); made.clear(); },
  };
}
