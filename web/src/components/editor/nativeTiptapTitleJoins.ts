import type { Editor } from "@tiptap/core";
import { Fragment } from "@tiptap/pm/model";
import { TextSelection, type Transaction } from "@tiptap/pm/state";
import { projectedBlocks, type NativeProjectedBlock } from "./nativeTiptapBinding";
import { nativeTiptapTextFields } from "./nativeTiptapTextFields";
import { inlineDatabaseTitleJoin, pageTitleJoin } from "@/lib/inlineDatabaseRequests";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { hiddenCode, holdsItsHolder, joinTarget, mergeOptions, PASSED_OVER, takeOut, TEXT_NODES, wordJoins, type MergeOptions } from "./nativeTiptapJoinTargets";

// A line or a caption joined to a title — a page's or an inline database's —
// for Backspace at their start (nativeTiptapMergeKeys).

/**
 * Puts a line's words at the end of a title and takes the line out; all a
 * column or synced block holds goes by the graph's rules, as join's does
 * (holdsItsHolder), so a column it empties goes rather than staying empty.
 */
export function joinLineToTitle(editor: Editor, line: NativeProjectedBlock, titleJoin: () => ReturnType<typeof inlineDatabaseTitleJoin>,
  options: MergeOptions | undefined) {
  const words = line.node.textContent;
  // With no title to take its words the line stays, as joinTitle leaves it.
  if (options && holdsItsHolder(editor.state.doc, line)) {
    if (titleJoin()) options.removeWith(line.nativeId, () => joinTitle(editor, words, () => {}, titleJoin, options));
    return true;
  }
  return joinTitle(editor, words, tr => takeLine(tr, line), titleJoin, options);
}

/**
 * Backspace at a caption's start puts its words at the end of the last text
 * that shows before its block, as a line's go, and the caption closes; with
 * only pictures, media and embeds before it, at the end of the page's title
 * (a bookmark's caption after a video and an embed); a code block's
 * caption, at the end of its code. Null when the
 * caret is not at a caption's start.
 */
export function joinCaption(editor: Editor, byWord: boolean) {
  const { state, view } = editor, { selection } = state;
  if (!editor.isEditable || imeComposing(view) || !(selection instanceof TextSelection) || !selection.empty
    || selection.$from.parent.type.name !== "nativeCaption" || selection.$from.parentOffset !== 0) return null;
  const blocks = projectedBlocks(state.doc);
  const field = nativeTiptapTextFields(blocks).find(candidate => candidate.field === "caption" && candidate.contentFrom === selection.from);
  if (!field) return false;
  // A code block's own code is the text before its caption (a diagram's caption joins its
  // code), but for a diagram shown alone, whose code shows no text (hiddenCode).
  const target = TEXT_NODES.has(field.block.node.type.name) && !hiddenCode(field.block) ? field.block : joinTarget(blocks, field.block, -1);
  if (byWord && target && !wordJoins(target)) return true;
  const options = mergeOptions(editor), words = field.node.textContent;
  // The caption goes with its words in the same step, so one Undo brings both back (a diagram's caption joined to
  // its code, a picture's caption). Emptied and left in place, the page
  // wrote it as shown (nativeTiptapGraphProps), and it closed only as the caret left it, an Undo of its own.
  const close = (tr: Transaction) => {
    const attrs = field.block.container.attrs;
    tr.delete(field.contentFrom - 1, field.contentFrom - 1 + field.node.nodeSize);
    const props = { ...attrs.props, caption: [], ...attrs.props?.captionVisible === true ? { captionVisible: false } : {} };
    tr.setNodeMarkup(field.block.contentFrom - 2, undefined, { ...attrs, props });
  };
  if (!target) {
    const before = blocks.slice(0, blocks.indexOf(field.block));
    if (field.block.projectionParentId || !before.every(block => PASSED_OVER.has(String(block.container.attrs.kind)) || hiddenCode(block))
      || !options) return true;
    const pageId = options.pageId();
    return joinTitle(editor, words, close, () => pageTitleJoin(pageId), options);
  }
  if ("database" in target) {
    const id = target.database.nativeId;
    return joinTitle(editor, words, close, () => inlineDatabaseTitleJoin(id), options);
  }
  const tr = state.tr, end = target.contentFrom + target.node.content.size;
  const text = target.node.type.name === "nativeCode" ? Fragment.from(words ? state.schema.text(words) : []) : field.node.content;
  close(tr);
  tr.insert(end, text);
  view.dispatch(tr.setSelection(TextSelection.create(tr.doc, end)).scrollIntoView());
  return true;
}

/** Takes a joined line out; the page keeps a line of its own, its only one emptied instead. */
export function takeLine(tr: Transaction, line: NativeProjectedBlock) {
  if (tr.doc.childCount === 1 && line.container === tr.doc.firstChild) {
    tr.setNodeMarkup(line.contentFrom - 2, undefined, { ...line.container.attrs, kind: "paragraph", props: {} });
    if (line.node.content.size) tr.delete(line.contentFrom, line.contentFrom + line.node.content.size);
  } else takeOut(tr, line);
}

/** Puts words at the end of a title, one Undo bringing both back as they were. */
function joinTitle(editor: Editor, words: string, clear: (tr: Transaction) => void,
  titleJoin: () => ReturnType<typeof inlineDatabaseTitleJoin>, options: MergeOptions | undefined) {
  const title = titleJoin();
  if (!title) return true;
  const prior = title.title, next = prior + words;
  options?.withNextUndo((forward) => {
    const current = titleJoin();
    if (current?.title === (forward ? prior : next)) current.set(forward ? next : prior);
  });
  const tr = editor.state.tr;
  clear(tr);
  // The title takes the caret, a database's by the next frame: the page lets
  // go of the focus first, so a line gone from under a database, nothing to
  // write in after it, doesn't leave the database chosen (as a block with no
  // text the selection lands on is, nativeTiptapWidgetSelection) beside the
  // title's caret: the caret alone shows (⌫ joining a line under a database
  // to its title, the caret at the title's end and the database not chosen).
  if (editor.view.hasFocus()) editor.view.dom.blur();
  editor.view.dispatch(tr);
  title.set(next, prior.length, options?.undo);
  return true;
}

