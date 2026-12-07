import type { MouseEvent } from "react";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { quoteSpans, renderCommentRichText } from "./commentModel";

/**
 * A discussion's quote, its page and database mentions drawn as mentions by
 * their names now (quoteSpans) — redrawn as a page is renamed. A mention
 * pressed opens its page, as Notion's quote does, in the discussions and in
 * a page's updates alike (seen 2026-12-05 in Chrome at 1440, two tabs), and
 * the press goes no further: not to the discussion the quote links to.
 */
export function CommentQuoteWords({ body, words = false }: { body: unknown; words?: boolean }) {
  usePeopleDirectoryRevision();
  const stopOpened = (event: MouseEvent<HTMLSpanElement>) => {
    if (event.defaultPrevented) event.stopPropagation();
  };
  return <span data-comment-quote-words="" onClick={stopOpened}>{renderCommentRichText(quoteSpans(body, { words }))}</span>;
}
