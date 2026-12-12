import { useActiveCommentThreads } from "../comments/commentPanelEvents";

// Words of a database value a thread was left on: the server marks them with
// the thread's id in the value (comment_cell_anchors.go) and, while the
// thread is open, they have a discussion's yellow ground and underline,
// faint at rest and darker while a window or card shows the thread, and
// pressing them opens the thread. A resolved or deleted thread's words look
// as any other, and a reopened one's are marked again: its mark stays in the
// value, which resolving, reopening or deleting a thread does not write, so
// no edit is listed for them. Words a new comment is being written on
// look the same, and fainter while its draft is put away, until it is sent
// or deleted. The line sits 1px under the words.

const ACTIVE = "background: rgba(255, 203, 0, 0.24); border-bottom: 2px solid rgb(255, 203, 0); padding-bottom: 1px;";
const REST = "background: rgba(255, 203, 0, 0.12); border-bottom: 2px solid rgba(255, 203, 0, 0.35); padding-bottom: 1px;";
const PENDING = `[data-rich-cell-editor] [data-comment-pending="writing"] { ${ACTIVE} }
[data-rich-cell-editor] [data-comment-pending="kept"] { ${REST} }`;

/** The marks of the open threads named, and of words a comment is being written on, in any database value's text. */
export function CellCommentMarks({ threadIds }: { threadIds: readonly string[] }) {
  const active = useActiveCommentThreads();
  const select = (ids: readonly string[]) => ids.map((id) => `:is([data-rich-cell-text], [data-rich-cell-editor]) [data-comment-id~="${CSS.escape(id)}"]`);
  const rule = (selectors: readonly string[], style: string) => selectors.length ? `${selectors.join(",\n")} { ${style} }` : "";
  return <style data-cell-comment-marks>{[
    rule(select(threadIds), REST),
    rule(select(threadIds.filter((id) => active.includes(id))), ACTIVE),
    PENDING,
  ].join("\n")}</style>;
}
