// What the page's chosen words take from either of their tools — the
// desktop's panel under them (NativeTiptapSelectionToolbar) and a touch
// screen's line of tools (PhoneSelectionTools): a comment on them, a
// reaction to them, and their colors.
import type { Editor } from "@tiptap/core";
import type { EditorState } from "@tiptap/pm/state";
import { openComments } from "@/components/comments/commentPanelEvents";
import { commentTextPlaces, hasQuotePlaces } from "@/components/comments/commentQuotePlaces";
import { pendingCommentBox } from "@/components/comments/pendingCommentMark";
import { PICKER_WIDTH } from "@/components/page/AnchoredEmojiPicker";
import { POPOVER_MARGIN } from "@/lib/popoverPlacement";
import { chosenCommentText } from "./nativeTiptapChosenComment";
import { rememberUsedEditorColor } from "./colorMemory";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { mayComment } from "./mayComment";
import { focusEditorNow } from "./nativeTiptapFocus";
import { colorTakenOff, selectionColorChange } from "./selectionToolbarModel";
import type { useTextReactionStarter } from "./TextReactions";

type ReactionStarter = NonNullable<ReturnType<typeof useTextReactionStarter>>;

/**
 * Starts a comment on the chosen words: they keep their mark while it is
 * written (pendingCommentMark.ts) and nothing stays chosen. False where the
 * words take none, or from someone who may not comment on the page.
 */
export function commentOnChosenWords(editor: Editor, adapter: NativeEditorGraphAdapter) {
  const chosen = mayComment(adapter) ? chosenCommentText(editor.state) : null;
  if (!chosen) return false;
  openComments({ pageId: adapter.pageId, blockId: chosen.blockId, compose: true,
    initialQuote: chosen.quote, initialQuoteStart: chosen.start, initialQuoteEnd: chosen.end,
    ...(hasQuotePlaces(chosen.places) ? { initialQuotePlaces: chosen.places } : {}) });
  editor.commands.setTextSelection(editor.state.selection.to);
  return true;
}

/**
 * Opens the reaction picker for the chosen words, its middle under theirs —
 * or over them where the window ends — the words losing their selection but
 * keeping a mark while it is open, the picker's filter taking the keys. False
 * where the words take none. Closed by Escape there, the next letter goes
 * after the words.
 */
export function reactToChosenWords(editor: Editor, adapter: NativeEditorGraphAdapter, reaction: ReactionStarter, button: HTMLElement) {
  const chosen = mayComment(adapter) ? chosenCommentText(editor.state) : null;
  if (!chosen) return false;
  const words = pendingCommentBox(commentTextPlaces(chosen.blockId, chosen.start, chosen.end, chosen.places))
    ?? button.getBoundingClientRect();
  const width = Math.min(PICKER_WIDTH, window.innerWidth - 2 * POPOVER_MARGIN);
  reaction({ anchor: new DOMRect(words.left + words.width / 2 - width / 2, words.top, width, words.height),
    pageId: adapter.pageId, blockId: chosen.blockId, quote: chosen.quote, quoteStart: chosen.start, quoteEnd: chosen.end, places: chosen.places });
  editor.commands.setTextSelection(editor.state.selection.to);
  return true;
}

/**
 * Opens the reaction picker for words of the page's title, as for the page's
 * other words: the reaction is the page's own (TextReactions), and the words
 * lose their selection and the title its focus, nothing taking it after the
 * pick (no tools, the keyboard down, the page's discussion under the title).
 */
export function reactToTitleWords(field: Editor, pageId: string, reaction: ReactionStarter, button: HTMLElement) {
  const { from, to } = field.state.selection;
  const start = field.view.coordsAtPos(from), end = field.view.coordsAtPos(to);
  const words = start.top === end.top ? new DOMRect(start.left, start.top, end.right - start.left, start.bottom - start.top)
    : button.getBoundingClientRect();
  const width = Math.min(PICKER_WIDTH, window.innerWidth - 2 * POPOVER_MARGIN);
  field.commands.setTextSelection(to);
  field.view.dom.blur();
  reaction({ anchor: new DOMRect(words.left + words.width / 2 - width / 2, words.top, width, words.height), pageId, page: true });
}

/**
 * Colors the chosen words with `token`, a text color or a background, the
 * other kind left as it was; the color is remembered for "최근 사용" and ⌘⇧H.
 * Suggesting, it is suggested.
 */
export function colorChosenWords(editor: Editor, token: string, how: ColorsWords) {
  rememberUsedEditorColor(token);
  setWordsColor(editor, token, how);
}

/** ⌘⇧H: the color last used goes on the chosen words, and off them again where all of them have it. */
export function turnLastColorOfWords(editor: Editor, last: string, how: ColorsWords) {
  const takesOff = wordsHaveColor(editor.state, last);
  if (!takesOff) rememberUsedEditorColor(last);
  // Suggesting, the words are looked at once what was asked before is suggested.
  if (how.suggest) how.suggest({ [selectionColorChange(last).kind]: last }, true);
  else setWordsColor(editor, takesOff ? colorTakenOff(last) : last, how);
}

type ColorsWords = { suggest?: (change: Record<string, string>, turns?: boolean) => void; writable: boolean };

function wordsHaveColor({ doc, schema, selection }: EditorState, token: string) {
  const mark = schema.marks[markOfColor(token)]!.create({ stringValue: token });
  let some = false, all = true;
  doc.nodesBetween(selection.from, selection.to, (node, _pos, parent) => {
    if (!node.isInline || !parent?.type.allowsMarkType(mark.type)) return;
    some = true;
    if (!mark.isInSet(node.marks)) all = false;
  });
  return some && all;
}

const markOfColor = (token: string) => selectionColorChange(token).kind === "color" ? "nativeColor" : "nativeBackground";

function setWordsColor(editor: Editor, token: string, how: ColorsWords) {
  const change = selectionColorChange(token);
  if (how.suggest) {
    how.suggest({ [change.kind]: change.value ?? "" });
    // The keys go to the text again from the menu it was picked in, as they do when not suggesting.
    focusEditorNow(editor);
    return;
  }
  if (!how.writable) return;
  const mark = markOfColor(token);
  if (change.value === null) editor.chain().focus().unsetMark(mark).run();
  else editor.chain().focus().setMark(mark, { stringValue: change.value }).run();
}
