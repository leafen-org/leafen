// The newest messages of the conversations read since the messenger opened,
// as they last stood on the screen or as they were read ahead
// (warmPages.ts): one opened shows them at once, and what the server answers
// takes their place. Kept in this page's memory alone — another signing in
// here loads the page anew —, and followed meanwhile, so what was deleted or
// changed since never shows.
import { inviteesGone, withWhoCame } from "./invitees";
import { listen } from "./liveBus";
import type { ShownMessage } from "./Message";
import { withRepliesOf, type RawMessage } from "./raw";
import { SAID, unheard } from "./unheard";

// How many messages of a conversation, and how many conversations.
const MESSAGES = 50;
const CONVERSATIONS = 60;

const pages = new Map<string, ShownMessage[]>();

/** Keeps a conversation's newest messages as they stand now. */
export function keepPage(conversation: string, messages: ShownMessage[]) {
  // The one kept now is the last to go.
  pages.delete(conversation);
  if (messages.length === 0) return;
  pages.set(conversation, messages.slice(-MESSAGES));
  if (pages.size > CONVERSATIONS) pages.delete(pages.keys().next().value!);
}

/** What was kept of it; none for one not read yet. */
export function keptPage(conversation: string): ShownMessage[] {
  return pages.get(conversation) ?? [];
}

/** Whether anything is kept of it. */
export const hasPage = (conversation: string): boolean => pages.has(conversation);

/** What was kept of one left with something unread, where all of that and
 * some before it is in it and no more than `most` — else none: the page read
 * from where the reader was ends where this one does. */
export function keptFrom(conversation: string, read: string, most: number): ShownMessage[] {
  const page = keptPage(conversation);
  const after = page.filter((message) => Number(message.ts) > Number(read)).length;
  return after < page.length && after < most ? page : [];
}

/** A message come to a conversation not open now, put at the end of what is kept of it. */
export function addToPage(conversation: string, message: ShownMessage) {
  const page = pages.get(conversation);
  if (page && !page.some((one) => one.ts === message.ts)) pages.set(conversation, [...page, message].slice(-MESSAGES));
}

// The messages of before changed at once, or the reader no longer in it.
const emptied = /(_history_changed|_left|_deleted)$/;

listen((event) => {
  // What happened unheard — while the line was down, or before it was up — leaves nothing kept till then known to stand.
  if (event.type === "hello") return unheard(event, SAID) ? pages.clear() : undefined;
  const gone = inviteesGone(event);
  if (gone) for (const [conversation, page] of pages) pages.set(conversation, withWhoCame(page, gone));
  if (typeof event.channel !== "string") return;
  if (emptied.test(event.type)) return letGoOfPage(event.channel);
  const page = pages.get(event.channel);
  if (!page || event.type !== "message") return;
  if (event.subtype === "message_deleted") {
    const thread = event.thread as RawMessage | undefined;
    pages.set(event.channel, page.filter((one) => one.ts !== event.deleted_ts).flatMap((one) => (thread && one.ts === thread.ts ? withRepliesOf(one, thread) ?? [] : one)));
  }
  // Changed, it is read again as the conversation opens.
  else if (event.subtype === "message_changed") pages.delete(event.channel);
});

/** One the reader may no longer read keeps nothing here. */
export function letGoOfPage(conversation: string) {
  pages.delete(conversation);
}
