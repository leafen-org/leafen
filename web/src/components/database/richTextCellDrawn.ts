import { type Node as ProseMirrorNode } from "@tiptap/pm/model";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import { pmOffsetAt } from "../editor/nativeTiptapInline";

/* What a field draws over its words (richTextCellEngine.ts), none of it theirs: its lines on one, the words a comment is written on. */

// One space for each run of line breaks, in the stylesheet's hands: a cell
// reads "a b" for lines a, b with or without a blank line between them.
export function lineSpaces(doc: ProseMirrorNode) {
  const field = doc.firstChild!, spaces: Decoration[] = [];
  field.forEach((node, offset, index) => {
    if (node.type.name === "hardBreak" && (!index || field.child(index - 1).type.name !== "hardBreak")) {
      spaces.push(Decoration.widget(offset + 1, () => {
        const space = document.createElement("span");
        space.dataset.cellLineSpace = "";
        space.textContent = " ";
        return space;
      }, { side: -1, ignoreSelection: true, key: "cell-line-space" }));
    }
  });
  return spaces.length ? DecorationSet.create(doc, spaces) : null;
}

/** Words a new comment is being written on, its draft kept for, or just sent on (CellComments). */
export type CellCommentPending = { start: number; end: number; kept: boolean; sent?: boolean };

// Those words marked: a thread's yellow while the comment is written, fainter
// while its draft is put away, and once sent until the value brings the thread's
// own mark; the colors are CellCommentMarks'.
export function pendingCommentWords(doc: ProseMirrorNode, pending: CellCommentPending | null | undefined) {
  if (!pending || pending.end <= pending.start) return null;
  const field = doc.firstChild!.content;
  const from = 1 + pmOffsetAt(field, pending.start), to = Math.min(1 + pmOffsetAt(field, pending.end), 1 + field.size);
  if (to <= from) return null;
  let marked = false;
  if (pending.sent) doc.nodesBetween(from, to, (node) => {
    marked ||= node.marks.some((mark) => mark.type.name === "nativeAnnotation" && String(mark.attrs.stringValue).includes("\"commentId\""));
  });
  return marked ? null : DecorationSet.create(doc, [Decoration.inline(from, to, { "data-comment-pending": pending.kept ? "kept" : "writing" })]);
}
