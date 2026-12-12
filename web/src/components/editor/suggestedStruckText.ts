import type { Node as ProseMirrorNode } from "@tiptap/pm/model";
import type { EditorState, Transaction } from "@tiptap/pm/state";
import { ReplaceStep } from "@tiptap/pm/transform";

/**
 * Text already suggested away (struck through) while suggesting: there is
 * nothing more to suggest away in it, so the keys that take text away pass
 * over it instead.
 */

/** Whether an inline node is text (or an atom) a suggestion takes away. */
export function suggestedAway(node: ProseMirrorNode | null | undefined) {
  const value = node?.marks.find((mark) => mark.type.name === "nativeAnnotation")?.attrs.stringValue;
  if (typeof value !== "string") return false;
  try {
    return (JSON.parse(value) as { suggestion?: unknown }).suggestion === "delete";
  } catch {
    return false;
  }
}

function lowSurrogate(code: number) {
  return code >= 0xdc00 && code <= 0xdfff;
}

function highSurrogate(code: number) {
  return code >= 0xd800 && code <= 0xdbff;
}

/**
 * Where the caret goes when Backspace (or Delete) meets struck text right
 * before (or after) it: past one of its characters, nothing suggested (a
 * line ending in struck "ij", the caret after them: Backspace three times,
 * fast or slow, strikes only "h", the caret before it; Delete three times
 * before struck "t " strikes only "l", the caret after it). Null when the
 * key is another or the character there stands.
 */
export function struckCrossing(state: EditorState, key: { key: string; altKey: boolean; ctrlKey: boolean; metaKey: boolean }) {
  if (key.altKey || key.ctrlKey || key.metaKey || (key.key !== "Backspace" && key.key !== "Delete")) return null;
  if (!state.selection.empty) return null;
  const $at = state.selection.$from;
  if (!$at.parent.isTextblock) return null;
  const back = key.key === "Backspace";
  const node = back ? $at.nodeBefore : $at.nodeAfter;
  if (!node || !suggestedAway(node)) return null;
  let width = 1;
  if (node.isText && node.text) {
    const text = node.text;
    width = back
      ? text.length > 1 && lowSurrogate(text.charCodeAt(text.length - 1)) && highSurrogate(text.charCodeAt(text.length - 2)) ? 2 : 1
      : text.length > 1 && highSurrogate(text.charCodeAt(0)) && lowSurrogate(text.charCodeAt(1)) ? 2 : 1;
  }
  return back ? $at.pos - width : $at.pos + width;
}

/**
 * Whether a change only takes struck text away (⌥Backspace after a struck
 * word, a selection of struck words): it changes nothing, so nothing is
 * suggested and the caret stays.
 */
export function onlyStruckRemoved(tr: Transaction) {
  return tr.steps.length > 0 && tr.steps.every((step, index) => {
    if (!(step instanceof ReplaceStep) || step.slice.size > 0 || step.from >= step.to) return false;
    let struck = true;
    tr.docs[index].nodesBetween(step.from, step.to, (node) => {
      if (node.isInline && !suggestedAway(node)) struck = false;
      return !node.isInline;
    });
    return struck;
  });
}
