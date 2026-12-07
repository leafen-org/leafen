import type { TextSpan } from "@/lib/types";
import { personValue, storePersonValue, parseStored } from "@/lib/browserStorage";
import { sanitizeTextSpans } from "@/lib/textOperations";
import { createCommentDraftStore, type CommentDraftStore } from "./commentDraftStore";
import { commentDraftEmpty } from "./commentModel";

/**
 * Words left in a page's comment field or a thread's reply box outlive the
 * field: the page left, reloaded or opened in another tab, they are there
 * again when the field comes back — a page's under "댓글 추가", a reply's in
 * its box, open — until they are sent or taken out, as Notion's (seen
 * 2026-12-05 in Chrome, two tabs at different times: a page's comment words
 * after another page and a reload, a reply's after another page and in a
 * new tab). Before, the words went with the field, without a word, and a
 * phone's Enter, which starts a new line there, left a person thinking
 * words sent that were lost with the page.
 *
 * The words are the person's, on this browser (browserStorage person
 * values), one value per field, and a field's store is the one every field
 * for it shares while the app is open.
 */

/** What a kept draft is the words of: a page's (or a database page's) new comment, or a thread's reply. */
export type KeptDraftPlace = { page: string } | { reply: string };

const NAME = "leafen:comment-draft";
const stores = new Map<string, CommentDraftStore>();

function placePart(place: KeptDraftPlace) {
  return "page" in place ? `page:${encodeURIComponent(place.page)}` : `reply:${encodeURIComponent(place.reply)}`;
}

function storedSpans(userId: string, part: string): TextSpan[] {
  const stored = parseStored(personValue(NAME, { userId, part })) as { spans?: unknown } | null;
  return sanitizeTextSpans(stored?.spans) ?? [];
}

/** The draft store of a field that keeps its words (KeptDraftPlace), the same one each time it is asked for. */
export function keptCommentDraftStore(userId: string, place: KeptDraftPlace): CommentDraftStore {
  const part = placePart(place);
  const key = `${userId}\u0000${part}`;
  let store = stores.get(key);
  if (store) return store;
  const kept = createCommentDraftStore(storedSpans(userId, part));
  stores.set(key, store = kept);
  kept.subscribe(() => {
    const spans = kept.get();
    storePersonValue(NAME, commentDraftEmpty(spans) ? null : JSON.stringify({ spans }), { userId, part });
  });
  return kept;
}
