import { Extension } from "@tiptap/core";
import { Plugin, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { appleTouchDevice } from "@/lib/iosViewport";
import { imeComposing } from "@/lib/fieldKeyBoundary";

/** When ProseMirror last saw a composition end — its own state, outside its typings. */
type CompositionEndSeen = { input?: { compositionEndedAt: number } };

/** ProseMirror's own "long ago" for a composition's end. */
const LONG_AGO = -2e8;

// Safari, the Mac app's and a phone app's window, and every browser of an iPhone or iPad.
const webKit = typeof navigator !== "undefined" && /Apple Computer/u.test(navigator.vendor);
// Whose key that ends a composition is the field's: a Mac's. An iPhone's or iPad's Return keeps its own way (AppleTouchPlainText).
const macWebKit = webKit && !appleTouchDevice();

/**
 * The key that ends a composition is the field's in WebKit as it is in
 * Chrome (fieldKeyBoundary.ts). WebKit ends the composition before that key
 * comes: compositionend, then its keydown, not composing — the key's own
 * code (Enter 13) where the input method passed it on, as macOS's Korean
 * input method in marked-text mode passes on the Enter, Space or arrow that
 * ends a syllable; 229 where it kept the key. ProseMirror, in Safari, drops
 * every key that comes within half a second of a composition's end, taking
 * it for the input method's (Japanese's Enter that confirms a conversion),
 * and leaves it to the browser: in the desktop app a table cell's Enter
 * missed the cell's own Enter, the browser broke the line itself and the
 * syllable typed next landed in front of the cell's words ("나가", recorded
 * 2026-11-21 with the input method's calls played on the app's WebKit in
 * their recorded order); a new page's title kept its Enter.
 *
 * So a key that is the field's — the editor not composing, the key not the
 * input method's (imeComposing) — clears ProseMirror's mark of the
 * composition's end before ProseMirror reads it, and goes on to the
 * editor's keys as Chrome's does: a title's Enter goes to the body with the
 * syllable it ended, a line's starts the next line, a comment's sends, a
 * database cell's confirms, and a table block cell's goes to the cell below,
 * the last row's staying (a table cell's Enter after "가" typed with macOS's
 * Korean input method leaves "가" in its cell, the next syllable going into
 * the cell below; in the last row both stay). A key the input method kept
 * still comes as 229, the input
 */
export const CompositionEndKey = Extension.create({
  name: "compositionEndKey",
  addProseMirrorPlugins() {
    if (!webKit) return [];
    // Where the marked words stood when WebKit set out to put the chosen
    // ones in (commitInPlace), and the place its deletion left the caret.
    let marked: Marked | null = null;
    // The chosen words put in as the composition ends (settleLine).
    let chosen = "";
    return [new Plugin({
      view: keepMarkedWordsChosen,
      props: {
        handleDOMEvents: {
          keydown: (view, event) => {
            const seen = (view as unknown as CompositionEndSeen).input;
            if (macWebKit && seen && !imeComposing(view) && !imeComposing(event)) seen.compositionEndedAt = LONG_AGO;
            return false;
          },
          beforeinput: (view, event) => {
            if (event.inputType === "deleteCompositionText") marked = markedWords(view, event);
            else if (event.inputType === "insertFromComposition" && marked) {
              if (drawnAgain(view, marked) && event.cancelable) {
                event.preventDefault();
                chosen = event.data ?? "";
                return true;
              }
              const words = marked;
              marked = null;
              return commitInPlace(view, event, words);
            }
            return false;
          },
          input: (view, event) => {
            if ((event as InputEvent).inputType === "deleteCompositionText" && marked) marked.left = caretOf(view);
            return false;
          },
          compositionend: (view) => {
            const words = marked, put = chosen;
            marked = null;
            chosen = "";
            // Taken out and none put in by WebKit, once ProseMirror has ended the composition too.
            if (words) queueMicrotask(() => settleLine(view, words, put));
            return false;
          },
        },
      },
    })];
  },
});

/**
 * A field left while its words are still marked (the ✓ over an iPhone's
 * keyboard, a press on the page's title) loses the focus first, and WebKit
 * then puts the marked words in for good: it chooses them, which gives the
 * field its focus back, and puts the same words in over what is chosen. The
 * editor's answer to that focus drew its own caret, after the marked words,
 * so they went in behind themselves: "かいぎかいぎ", on an empty line and
 * after other words alike. What is chosen as the focus comes to a field still
 * composing is chosen again once the editor has answered.
 */
function keepMarkedWordsChosen(view: EditorView) {
  const { dom } = view;
  let marked: Range | null = null;
  const comes = () => {
    const selection = imeComposing(view) ? dom.ownerDocument.getSelection() : null;
    marked = selection?.rangeCount ? selection.getRangeAt(0).cloneRange() : null;
  };
  // Heard after ProseMirror's own listener, which this editor's view had before its plugins'.
  const answered = () => {
    const range = marked;
    marked = null;
    if (!range || range.collapsed || !dom.contains(range.commonAncestorContainer)) return;
    const selection = dom.ownerDocument.getSelection();
    if (selection?.isCollapsed) selection.setBaseAndExtent(range.startContainer, range.startOffset, range.endContainer, range.endOffset);
  };
  dom.addEventListener("focus", comes, true);
  dom.addEventListener("focus", answered);
  return {
    destroy: () => {
      dom.removeEventListener("focus", comes, true);
      dom.removeEventListener("focus", answered);
    },
  };
}

type Caret = { node: globalThis.Node; offset: number } | null;
type Marked = { text: Text; length: number; from: number; to: number; words: string; left: Caret; /** Where they stand in the document, -1 where that isn't told. */ at: number };

function caretOf(view: EditorView): Caret {
  const selection = view.dom.ownerDocument.getSelection();
  return selection?.anchorNode ? { node: selection.anchorNode, offset: selection.anchorOffset } : null;
}

// The marked words WebKit is about to take out: one text's run in the editor.
function markedWords(view: EditorView, event: InputEvent): Marked | null {
  const range = event.getTargetRanges()[0];
  const text = range?.startContainer;
  if (!range || !(text instanceof Text) || range.endContainer !== text || !view.dom.contains(text)) return null;
  return { text, length: text.length, from: range.startOffset, to: range.endOffset, words: text.data.slice(range.startOffset, range.endOffset), left: null,
    at: placeOf(view, text, range.startOffset) };
}

function placeOf(view: EditorView, text: Text, offset: number): number {
  try {
    return view.posAtDOM(text, offset);
  } catch {
    return -1;
  }
}

/**
 * WebKit puts an input method's chosen words in (macOS's Japanese input
 * method confirming a conversion with Enter) by taking the marked words out
 * and inserting the chosen ones where the caret then is. On a line that held
 * only the marked words, its taking out moved the block they stand in and
 * put an empty line's break and the caret before it, outside the text, and
 * left the marked words in place — so the chosen words went in there as a
 * line of their own on top of the editor's own, and what was typed next went
 * after the editor's (a new page's first line, recorded 2026-11-24 in the
 * desktop app with the input method's real keys: '日本号' twice; the
 * reported '日本語歌詞' over '日本語歌詞中文'). Where the editor has put the caret
 * back in the line by then, after the words still there, the chosen ones went
 * in behind them: an empty line's first Korean syllable read twice ("둘둘").
 * An iPhone's Safari does the same as a candidate over its keyboard is
 * pressed (Japanese, Chinese), its caret by then at the start of the line
 * after: '会議' stayed on its line and went in there too, '会議after'; on a
 * page's last line it read '会議会議'. Its Korean keyboard composes nothing.
 * So the chosen words go into the marked words' place, the caret after them,
 * and the stray break comes out, wherever the marked ones are still there or
 * the caret is anywhere but their line.
 */
function commitInPlace(view: EditorView, event: InputEvent, words: Marked): boolean {
  const { text, from, to } = words;
  const line = text.parentElement;
  const caret = caretOf(view);
  if (!event.cancelable || !line || !text.isConnected || !view.dom.contains(text)) return false;
  // The marked words still there are replaced; taken out, the chosen ones go where they were.
  const kept = text.length === words.length && text.data.slice(from, to) === words.words;
  if (!kept && (from > text.length || (caret && line.contains(caret.node)))) return false;
  event.preventDefault();
  const chosen = event.data ?? "";
  if (!kept) text.insertData(from, chosen);
  else if (words.words !== chosen) text.replaceData(from, to - from, chosen);
  if (words.left && !line.contains(words.left.node)) takeOutBreak(view, words.left.node.childNodes[words.left.offset]);
  takeOutBreaksBefore(view, line);
  view.dom.ownerDocument.getSelection()?.collapse(text, Math.min(text.length, from + chosen.length));
  return true;
}

/** Whether the document has the marked words where they stood. */
function inDocument(view: EditorView, { words, at }: Marked): boolean {
  return words !== "" && at >= 0 && at + words.length <= view.state.doc.content.size && view.state.doc.textBetween(at, at + words.length) === words;
}

/** Whether the editor drew the marked words' line again as WebKit took them out of it (settleLine). */
function drawnAgain(view: EditorView, words: Marked): boolean {
  return !view.dom.contains(words.text) && inDocument(view, words);
}

/**
 * A line that held only the marked words, whose block WebKit moved as it
 * took them out: the editor drew it again as its document has it, the words
 * in it and the browser's caret on the line after. The chosen words would go
 * in there, and a syllable erased to nothing as it was composed (Backspace
 * on its last letter) would keep that letter. The document takes the chosen
 * words, none for an erased one, in the marked ones' place, the caret after
 * them.
 */
function settleLine(view: EditorView, words: Marked, chosen: string) {
  if (view.isDestroyed || !inDocument(view, words)) return;
  const { at } = words, to = at + words.words.length;
  const change = view.state.tr;
  if (chosen !== words.words) {
    if (chosen) change.insertText(chosen, at, to);
    else change.delete(at, to);
  }
  view.dispatch(change.setSelection(TextSelection.near(change.doc.resolve(at + chosen.length), -1)));
  const caret = view.domAtPos(at + chosen.length);
  takeOutBreaksBefore(view, caret.node);
  // The browser's caret too, which the editor would take for the person's.
  view.dom.ownerDocument.getSelection()?.collapse(caret.node, caret.offset);
}

/** Takes out WebKit's own break, not one of the editor's lines, which carry its view. */
function takeOutBreak(view: EditorView, node: globalThis.Node | null | undefined) {
  if (node instanceof HTMLBRElement && view.dom.contains(node) && !("pmViewDesc" in node && node.pmViewDesc)) node.remove();
}

/** Takes out the breaks WebKit put before the block a line stands in as it moved it. */
function takeOutBreaksBefore(view: EditorView, line: globalThis.Node) {
  for (let box: globalThis.Node | null = line; box && box !== view.dom; box = box.parentNode) takeOutBreak(view, box.previousSibling);
}
