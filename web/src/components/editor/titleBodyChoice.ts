import type { Editor } from "@tiptap/core";
import { Fragment, Slice, type Node as ProseMirrorNode } from "@tiptap/pm/model";
import { Selection, TextSelection, type EditorState } from "@tiptap/pm/state";
import { pageTitleJoin } from "@/lib/inlineDatabaseRequests";
import { closedLinesChosen } from "./closedToggleLines";
import { projectedBlocks } from "./nativeTiptapBinding";
import { nativeTiptapInstance, newNativeTiptapAttrs } from "./nativeTiptapIdentity";
import { nativeOffsetAt } from "./nativeTiptapInline";
import { holdsItsHolder, mergeOptions } from "./nativeTiptapJoinTargets";
import { takeLine } from "./nativeTiptapTitleJoins";
import { escapeHtml } from "./richtextHtmlEscaping";

// Words chosen across a page's title and its body: the title and the body
// are two editors, and a selection the browser makes stops at the edge of
// the one it started in, so the part in the title is held here and drawn
// as the page's selection is (a highlight, app/titleChosen.css), while the
// body's editor holds the part in the body — from its first line's start to
// the end in the body, the focus staying there. Keys, a copy, a cut, a paste
// and typing over it act on both parts as one selection
// (titleBodyChoiceKeys.ts): the title keeps its words before the chosen
// part, the body's chosen lines go, and what is left of the last one comes
// to the title's end, as Backspace at the body's start joins its first line.

const PAINT = "leafen-title-chosen";

type Chosen = {
  title: Editor;
  body: Editor;
  /** The title's end of the selection, a place in the title's editor; its part runs from there to the title's end. */
  at: number;
  /** Whether the selection began in the title (made going down) rather than in the body. */
  anchorInTitle: boolean;
  /** Where on screen the caret goes up and down from, as the browser keeps it for ↑ and ↓. */
  x: number;
};

let chosen: Chosen | null = null;

/** The words chosen across this body's page title and itself, while they are. */
export function titleBodyChosen(body?: Editor) {
  return chosen && (!body || chosen.body === body) ? chosen : null;
}

/**
 * The body's first place for a caret, where words chosen into the title
 * start in the body: its first line's start, when the body's first place to
 * stand is a line of text; null when it starts with a picture, a divider or
 * the like, which the caret can't pass going up to the title either.
 */
export function bodyStart(doc: ProseMirrorNode): number | null {
  const first = Selection.findFrom(doc.resolve(0), 1);
  return first instanceof TextSelection ? first.from : null;
}

/** Whether the body's selection is still the body's part of the words chosen. */
export function bodyPartHolds(state: EditorState) {
  const { selection } = state, start = bodyStart(state.doc);
  if (!chosen || !(selection instanceof TextSelection) || start === null || selection.from !== start) return false;
  return chosen.anchorInTitle ? selection.anchor === start : selection.head === start;
}

/** The end of the title's words, a place in its editor. */
export const titleEnd = (title: Editor) => title.state.doc.content.size - 1;

type HighlightRegistry = { set(name: string, highlight: unknown): void; delete(name: string): void };
type HighlightConstructor = new (...ranges: Range[]) => unknown;

function paint() {
  const highlights = (globalThis.CSS as unknown as { highlights?: HighlightRegistry } | undefined)?.highlights;
  const Highlight = (globalThis as unknown as { Highlight?: HighlightConstructor }).Highlight;
  if (!highlights || !Highlight) return;
  if (!chosen || chosen.title.isDestroyed) { highlights.delete(PAINT); return; }
  const { view } = chosen.title, end = titleEnd(chosen.title), at = Math.min(chosen.at, end);
  const range = view.dom.ownerDocument.createRange(), from = view.domAtPos(at), to = view.domAtPos(end);
  range.setStart(from.node, from.offset);
  range.setEnd(to.node, to.offset);
  highlights.set(PAINT, new Highlight(range));
}

/** The words chosen go back to being the body's alone (or nothing). */
export function clearTitleBodyChoice() {
  if (!chosen) return;
  chosen = null;
  paint();
}

/** The title's end of the words chosen moves (keys, a drag): to its end, the selection leaves the title. */
export function moveTitleEnd(at: number) {
  if (!chosen) return;
  chosen.at = Math.max(1, Math.min(at, titleEnd(chosen.title)));
  paint();
}

/**
 * Words chosen from the body up into the title: the body's part from its
 * selection's start (where it was begun) back to the body's first line,
 * the title's from `at` to its end.
 */
export function chooseUpIntoTitle(body: Editor, title: Editor, at: number, x: number) {
  const { state } = body, start = bodyStart(state.doc);
  if (start === null) return false;
  chosen = { title, body, at: Math.max(1, Math.min(at, titleEnd(title))), anchorInTitle: false, x };
  if (!bodyPartHolds(state)) body.view.dispatch(state.tr.setSelection(TextSelection.create(state.doc, state.selection.anchor, start)));
  paint();
  return true;
}

/**
 * Words chosen from the title down into the body: the title's part from where
 * its selection began to its end, the body's from its first line to `head`;
 * the body takes the focus.
 */
export function chooseDownIntoBody(title: Editor, body: Editor, head: number, x: number) {
  const { state } = body, start = bodyStart(state.doc);
  if (start === null) return false;
  chosen = { title, body, at: title.state.selection.anchor, anchorInTitle: true, x };
  body.view.dispatch(state.tr.setSelection(TextSelection.create(state.doc, start, Math.max(start, head))).scrollIntoView());
  if (!body.view.hasFocus()) body.view.focus();
  paint();
  return true;
}

/** The words chosen go back into the title alone: from where they began there to `head`, the title taking the focus. */
export function chooseInTitleOnly(head: number) {
  const current = chosen;
  if (!current) return;
  clearTitleBodyChoice();
  const { title } = current, end = titleEnd(title);
  const anchor = current.anchorInTitle ? current.at : end;
  title.view.dispatch(title.state.tr.setSelection(TextSelection.create(title.state.doc, Math.min(anchor, end), Math.max(1, Math.min(head, end)))));
  title.view.focus();
}

/** The caret alone in the title at `at` (← or ↑ over the words chosen, at their start). */
export function caretInTitle(at: number) {
  const current = chosen;
  if (!current) return;
  clearTitleBodyChoice();
  const { title } = current;
  title.view.dispatch(title.state.tr.setSelection(TextSelection.create(title.state.doc, Math.max(1, Math.min(at, titleEnd(title))))));
  title.view.focus();
}

/**
 * Words taken out across the title and the body chosen again as an Undo
 * brings them back, as they were: the title's from the letter they began at,
 * the body's part as the step left it, the focus in the body. What is typed
 * next takes those together and leaves the title's words before them. Nothing
 * is chosen where the body's part didn't come back.
 */
function chooseAgain(again: Chosen) {
  const { title, body } = again;
  if (title.isDestroyed || body.isDestroyed || bodyStart(body.state.doc) === null) return;
  chosen = { ...again, at: Math.max(1, Math.min(again.at, titleEnd(title))) };
  if (!bodyPartHolds(body.state)) { chosen = null; return; }
  if (!body.view.hasFocus()) body.view.focus();
  paint();
}

/** The chosen part of the title's words, as the title reads them. */
function titleWords(current: Chosen, prior: string) {
  const field = current.title.state.doc.firstChild!;
  return prior.slice(nativeOffsetAt(field.content, Math.max(0, current.at - 1)));
}

/**
 * The words chosen go, `typed` taking their place: the title keeps its words
 * before them, the body's chosen part goes and what is left of its last line
 * comes after them, the caret where they met (after `typed`) — one Undo
 * bringing all back, chosen again (chooseAgain), and Redo taking them out
 * again, the caret where they met once more. With `enter`, Enter over them:
 * what is left of the last line stays the body's first line, the caret at its
 * start, as Enter in the title splits it there. False when the title can't
 * take it (a database's or a read only page's), nothing changed.
 */
export function removeTitleBodyChoice(typed = "", enter = false) {
  const current = chosen, options = current ? mergeOptions(current.body) : undefined;
  const pageId = options?.pageId(), join = pageId ? pageTitleJoin(pageId) : null;
  if (!current || !options || !pageId || !join) return false;
  const prior = join.title, kept = prior.slice(0, prior.length - titleWords(current, prior).length);
  const { body } = current, tr = body.state.tr;
  if (!tr.selection.empty) tr.deleteSelection();
  // What is left of the last line chosen is the body's first line now.
  const start = bodyStart(tr.doc), line = start === null || enter ? undefined
    : projectedBlocks(tr.doc).find(block => block.contentFrom === start && block.node.type.name === "nativeText");
  const joined = line && !holdsItsHolder(tr.doc, line) ? line : undefined;
  if (joined) takeLine(tr, joined);
  const next = kept + typed + (joined?.node.textContent ?? "");
  clearTitleBodyChoice();
  options.withNextUndo((forward) => {
    const now = pageTitleJoin(pageId);
    if (now?.title !== (forward ? prior : next)) return;
    if (!forward) {
      now.set(prior);
      // The body's part comes back with the step's selection, set once the step has drawn it.
      queueMicrotask(() => chooseAgain(current));
    } else if (enter) now.set(next);
    else now.set(next, kept.length + typed.length, options.undo);
  });
  if (enter && start !== null) {
    body.view.dispatch(tr.setSelection(TextSelection.create(tr.doc, start)).scrollIntoView());
    join.set(next);
    return true;
  }
  if (body.view.hasFocus()) body.view.dom.blur();
  body.view.dispatch(tr);
  join.set(next, kept.length + typed.length, options.undo);
  return true;
}

/**
 * What a copy of the words chosen holds besides the body part's own: the
 * title's words, as a first heading before the body's lines — `words` for
 * text and HTML, `slice` the editor's own copy (the heading then the lines
 * whole from their first's start). Null when no words are chosen into the
 * title from this body.
 */
export function titleBodyCopy(body: Editor): { words: string; slice: Slice } | null {
  const current = titleBodyChosen(body);
  if (!current || !bodyPartHolds(body.state)) return null;
  const join = pageTitleJoin(mergeOptions(body)?.pageId() ?? "");
  const words = titleWords(current, join?.title ?? current.title.state.doc.textContent);
  const { state } = body, { schema } = state, { from, to } = state.selection, $from = state.doc.resolve(from);
  const lines = state.doc.slice($from.before(1), closedLinesChosen(state, true)?.to ?? to);
  const heading = schema.nodes.nativeBlock.create(newNativeTiptapAttrs("heading_1", {}, nativeTiptapInstance(null)),
    schema.nodes.nativeText.create(null, words ? schema.text(words) : null));
  return { words, slice: new Slice(Fragment.from(heading).append(lines.content), 0, lines.openEnd) };
}

/** A copy's HTML with the title's words as a first heading before its lines, inside the copy's own wrapper where it has one. */
export function titleHeadingHtml(html: string, words: string) {
  const heading = `<h1>${escapeHtml(words)}</h1>`, marker = html.indexOf("data-leafen-copy-id="), at = marker < 0 ? -1 : html.indexOf(">", marker);
  return at < 0 ? heading + html : html.slice(0, at + 1) + heading + html.slice(at + 1);
}
