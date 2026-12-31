import { TextSelection, type EditorState, type Selection, type Transaction } from "@tiptap/pm/state";
import { AddMarkStep, RemoveMarkStep, ReplaceStep } from "@tiptap/pm/transform";
import type { EditorView } from "@tiptap/pm/view";
import { TEXT_UNDO_CAPTURE_MS } from "@/lib/blockTextEditing";
import { imeComposing } from "@/lib/fieldKeyBoundary";

/** Whether what is chosen runs over more than one line of text. */
function overLines(selection: Selection): selection is TextSelection {
  return selection instanceof TextSelection && !selection.$from.sameParent(selection.$to);
}

/**
 * What the person did: a change a plugin appended to theirs (a pasted line's
 * typed rules, nativeTiptapClipboard; the caret line's focus) is not it, and
 * the page reads the last of them (2026-11-13: a paste over lines read as no change).
 */
function done(transaction: Transaction): Transaction {
  return transaction.getMeta("appendedTransaction") ?? transaction;
}

/** Whether a change only puts words in, or takes them out: no line or block of its own. */
function wordsOnly(transaction: Transaction) {
  return transaction.steps.length > 0 && transaction.steps.every(step => {
    if (!(step instanceof ReplaceStep)) return false;
    let inline = true;
    step.slice.content.forEach(node => { if (!node.isInline) inline = false; });
    return inline;
  });
}

/** Whether a change only formats words: bold, a color, a link. */
function formatsOnly(transaction: Transaction) {
  return transaction.steps.length > 0 && transaction.steps.every(step => step instanceof AddMarkStep || step instanceof RemoveMarkStep);
}

/** Whether a change put words over chosen lines, or took them out: typed, deleted, pasted, cut — not dropped. */
function overwritesLines(before: EditorState, transaction: Transaction) {
  return overLines(before.selection) && wordsOnly(done(transaction)) && done(transaction).getMeta("uiEvent") !== "drop";
}

/**
 * The page as an Undo of a typed change brings it back, with what it chooses.
 *
 * Typing starts where its text goes in. The caret held before it can still be
 * where it was before the click that placed it (2026-11-05: a row page's
 * body, after Undo had taken the caret to its title, held the line's end, and
 * Undo of what was typed at its start went there).
 *
 * What was typed, deleted, pasted or cut over lines goes back chosen just as
 * it was, from the letter the choice began at: the next letter typed replaces
 * that and nothing else. Chosen from the first line's start, as it once came
 * back, the words before the choice went with it too. Its moving end is at
 * the bottom however the choice was made (⇧→ and ⇧← after the ⌘Z move the
 * lower end). Typed letters undone leave the caret where they went in. A drop
 * puts what was dragged elsewhere and keeps its own choice.
 */
export function typedUndoStart(before: EditorState, transaction: Transaction, typing: boolean) {
  const step = transaction.steps[0], { selection } = before, { $from, $to } = selection;
  const insertedAt = typing && selection.empty && step instanceof ReplaceStep && step.from === step.to ? step.from : null;
  const chosen = insertedAt !== null && insertedAt !== selection.from ? TextSelection.create(before.doc, insertedAt)
    : overwritesLines(before, transaction) ? TextSelection.create(before.doc, $from.pos, $to.pos) : null;
  return chosen ? before.apply(before.tr.setSelection(chosen).setMeta("addToHistory", false)) : before;
}

/**
 * Words composed over all of a page's lines go into the first of them, as a
 * letter typed over them does. The engine takes chosen lines out as a
 * composition starts, and where that leaves the page no line, the first
 * letter stood in none: the line made for it was drawn under the composition,
 * which the browser then began anew after what it had ("ㅎ한" for "한").
 */
function composeInFirstLine(view: EditorView) {
  const { state } = view, { from, to } = state.selection;
  if (state.tr.deleteSelection().doc.childCount) return;
  view.dispatch(state.tr.delete(from, to));
}

/**
 * What is typed, deleted, pasted, cut or composed over chosen lines, and
 * typed on right after it, is one Undo with the lines it took out: one ⌘Z
 * brings the lines back, chosen as typedUndoStart says ("yz" typed over two
 * lines, ⌫ or ⌘V or ⌘X then "a", comes back with one ⌘Z; here the first once
 * took back only "z").
 * Composing (Korean, Japanese, Chinese) begun over chosen lines: the browser
 * takes the lines' words out as it starts, and the engine reads that as a
 * change of its own before the composed letters come (2026-11-13: the first
 * ⌘Z took back only the composed letter and left the lines joined). Typing on
 * goes with it as typing goes with typing (under TEXT_UNDO_CAPTURE_MS after
 * it, or one composition); a paste, a cut, a pause or anything else ends it.
 */
export function typingOverLines<Action>() {
  // The composition going on in the join: null for the one whose start took the lines out.
  let starting = false, joining: { action: Action; since: number; composition?: number | null } | null = null, compositions = 0;
  const compositionOf = (transaction: Transaction) => done(transaction).getMeta("composition") === undefined ? undefined : compositions;
  return {
    /** A composition starts in the page (before the engine reads what the browser took out). */
    start(view: EditorView) {
      compositions += 1;
      starting = !imeComposing(view) && overLines(view.state.selection);
      if (!starting) return;
      joining = null;
      composeInFirstLine(view);
    },
    /**
     * Which of the page's compositions a change is of, counted as they start: the engine gives the first change of one
     * the number of the one before it, when the page's marks changed as that ended.
     */
    composition: compositionOf,
    /** The action a change goes into: what took the lines out, for what is typed in their place. */
    joins(transaction: Transaction, typing: boolean) {
      const own = done(transaction), composition = compositionOf(transaction);
      if (!joining || !typing || own.getMeta("uiEvent") || !(own.time - joining.since < TEXT_UNDO_CAPTURE_MS
        || composition && (joining.composition === null || joining.composition === composition))) { joining = null; return null; }
      joining.composition = composition;
      return joining.action;
    },
    /** The action a change made (none when it joined one). */
    made(action: Action | null | undefined, before: EditorState, transaction: Transaction) {
      const own = done(transaction);
      if (action && (starting || overwritesLines(before, transaction))) {
        joining = { action, since: own.time, composition: compositionOf(transaction) ?? (starting ? null : undefined) };
      }
      starting = false;
    },
  };
}

/** How long after the first of a run of keys' line changes the next still goes into its step. */
export const KEY_LINES_JOIN_MS = 700;

/**
 * A change of the page's lines a key makes (Enter, Backspace joining lines,
 * Tab) goes into the step of the one before it while that step began under
 * KEY_LINES_JOIN_MS ago (Enter Enter at a list's last item — a new item,
 * then the list ended — up to 0.6 s apart comes back with one ⌘Z, 0.7 s
 * apart and more as two; three Enters 0.4 s apart come back as the first
 * two, then the third — the time runs from the step's first key, not its
 * last).
 * Typing, a paste, a drop, a cut or a typed shortcut (an input rule) between
 * them, or after, starts a step of its own: a letter 0.2 s after Enter came
 * back alone. So does formatting, which changes no line, and a key that puts
 * the page back as the step found it: ⌘B twice, or Tab then ⇧Tab, went into
 * one step, and its ⌘Z changed nothing.
 */
export function keyLineSteps<Action>() {
  let step: { action: Action; since: number; from: EditorState["doc"] } | null = null, keyed = false;
  return {
    /** The step a change goes into: the run's, for a key's change of lines. */
    joins(transaction: Transaction, structural: boolean, after: EditorState) {
      const own = done(transaction);
      keyed = structural && !own.getMeta("uiEvent") && !own.getMeta("nativeInputRule") && !formatsOnly(own);
      if (!keyed || !step || !(own.time - step.since < KEY_LINES_JOIN_MS) || step.from.eq(after.doc)) step = null;
      return step?.action ?? null;
    },
    /** The step a change made (none when it joined one). */
    made(action: Action | null | undefined, before: EditorState, transaction: Transaction) {
      step = keyed && action ? { action, since: done(transaction).time, from: before.doc } : null;
    },
  };
}
