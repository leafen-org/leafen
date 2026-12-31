import type { PageHistoryBlock } from "@/pageHistoryWire.generated";

// A discussion started on a page's words is an entry of its version history
// by who started it, and the line it stands on a change of it. The page's
// text keeps the discussion's mark on the words, so a line only commented on
// is one whose stored text differs from the entry before's by its marks
// alone: it is counted for a discussion new on it, and says so — the words
// under a discussion's yellow line, a speech bubble at the line's end
// (PageHistoryPreview). The server marks the discussions open at the version
// alone (page_history_comments.go): one resolved or deleted since the entry
// before takes its mark away, which changes nothing.

type Stored = Record<string, unknown>;

const isStored = (value: unknown): value is Stored => typeof value === "object" && value !== null && !Array.isArray(value);

/** Whether two runs of words are one text cut where a mark began or ended. */
function sameRun(left: unknown, right: Stored) {
  if (!isStored(left) || typeof left.text !== "string" || typeof right.text !== "string") return false;
  if ([left, right].some((run) => run.mention || run.equation !== undefined || run.emptyPiece)) return false;
  const { text: _left, ...leftForm } = left, { text: _right, ...rightForm } = right;
  const keys = Object.keys(leftForm);
  return keys.length === Object.keys(rightForm).length && keys.every((key) => JSON.stringify(leftForm[key]) === JSON.stringify(rightForm[key]));
}

/** A stored value without its discussions' marks, its runs of words joined where one was cut for a mark. */
export function withoutCommentMarks(value: unknown): unknown {
  if (Array.isArray(value)) {
    const joined: unknown[] = [];
    for (const item of value) {
      const plain = withoutCommentMarks(item), last = joined.at(-1);
      if (isStored(plain) && sameRun(last, plain)) joined[joined.length - 1] = { ...(last as Stored), text: `${(last as Stored).text}${plain.text}` };
      else joined.push(plain);
    }
    return joined;
  }
  if (!isStored(value)) return value;
  return Object.fromEntries(Object.entries(value).flatMap(([key, held]) => key === "commentId" ? [] : [[key, withoutCommentMarks(held)]]));
}

/** The discussions a stored value's words are marked with. */
function commentMarks(value: unknown, found = new Set<string>()): ReadonlySet<string> {
  if (Array.isArray(value)) for (const item of value) commentMarks(item, found);
  else if (isStored(value)) {
    if (typeof value.commentId === "string") for (const id of value.commentId.split(" ")) if (id) found.add(id);
    for (const held of Object.values(value)) commentMarks(held, found);
  }
  return found;
}

/** The blocks of a version a discussion was started on since the entry before it. */
export function pageHistoryCommentedBlocks(before: readonly PageHistoryBlock[], after: readonly PageHistoryBlock[]): ReadonlySet<string> {
  const previous = new Map(before.map((block) => [block.id, block]));
  return new Set(after.flatMap((block) => {
    const marks = commentMarks(block.content);
    if (marks.size === 0) return [];
    const held = commentMarks(previous.get(block.id)?.content);
    return [...marks].some((id) => !held.has(id)) ? [block.id] : [];
  }));
}
