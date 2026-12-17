import { useActiveCommentThreads } from "../comments/commentPanelEvents";
import "@/app/commentPending.css";

// Words of a database value a thread was left on: the server marks them with
// the thread's id in the value (comment_cell_anchors.go) and, while the
// thread is open, they have a discussion's yellow ground and underline,
// faint at rest and darker while a window or card shows the thread, and
// pressing them opens the thread. A resolved or deleted thread's words look
// as any other, and a reopened one's are marked again: its mark stays in the
// value, which resolving, reopening or deleting a thread does not write, so
// no edit is listed for them. Words a new comment is being written on
// look the same, and fainter while its draft is put away, until it is sent
// or deleted (commentPending.css). The line sits 1px under the words.

const ACTIVE = "background: rgba(255, 203, 0, 0.24); border-bottom: 2px solid rgb(255, 203, 0); padding-bottom: 1px;";
const REST = "background: rgba(255, 203, 0, 0.12); border-bottom: 2px solid rgba(255, 203, 0, 0.35); padding-bottom: 1px;";

/** The marks of the open threads named in any database value's text (words a comment is being written on: commentPending.css). */
export function CellCommentMarks({ threadIds }: { threadIds: readonly string[] }) {
  const active = useActiveCommentThreads();
  const select = (ids: readonly string[]) => ids.map((id) => `:is([data-rich-cell-text], [data-rich-cell-editor]) [data-comment-id~="${CSS.escape(id)}"]`);
  const rule = (selectors: readonly string[], style: string) => selectors.length ? `${selectors.join(",\n")} { ${style} }` : "";
  const rules = [rule(select(threadIds), REST), rule(select(threadIds.filter((id) => active.includes(id))), ACTIVE)].filter(Boolean).join("\n");
  // A view with no thread open puts no style sheet in the document: one coming
  // or going has the browser go through every element of it.
  return rules ? <style data-cell-comment-marks>{rules}</style> : null;
}
