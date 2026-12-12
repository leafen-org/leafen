import type { TextSpan } from "./types";
import { richTextParts, type RichTextParts } from "./richTextSummary";

/** The part of a line's new text between what it kept at its start and its end. */
export function addedText(previous: string, next: string) {
  let start = 0;
  while (start < previous.length && start < next.length && previous[start] === next[start]) start += 1;
  let end = 0;
  while (
    end < previous.length - start && end < next.length - start
    && previous[previous.length - 1 - end] === next[next.length - 1 - end]
  ) end += 1;
  return { before: next.slice(0, start), added: next.slice(start, next.length - end), after: next.slice(next.length - end) };
}

/**
 * The words a changed line took out, where they stood: its old text between
 * what it kept at its start and its end (addedText), shown struck and faded
 * before the words put in ("버전 첫 글 고침" changed to "버전 첫 글 two":
 * "고침" struck and faded in the words' own color before "two" on its blue).
 * Its spans are the old
 * text's, so its marks and mentions draw as they were.
 */
export type PageUpdateRemovedWords = { removed?: string; removedSpans?: TextSpan[] };

export function removedWords(
  previous: string, parts: RichTextParts<string>,
  /** The old text's spans and its words untrimmed, where its words have spans to match. */
  spans?: { rich: readonly TextSpan[]; plainText: string },
): PageUpdateRemovedWords {
  const removed = previous.slice(parts.before.length, previous.length - parts.after.length);
  if (!removed) return {};
  const cut = spans && richTextParts(spans.rich, spans.plainText, { before: parts.before, added: removed, after: parts.after });
  return { removed, ...(cut ? { removedSpans: cut.added } : {}) };
}
