// The open conversation's messages as far back as the reader has scrolled,
// read the way Slack's clients read them: the newest page first, the page
// before it each time the list reaches its top (conversations.history's
// cursor), and the newest page again after the live line comes back, merged
// with what was there so nothing that happened while it was down is
// missing. Going to a message reads the messages up to it and after it,
// the newer ones then read as the list reaches its bottom; until the
// newest is shown, new messages are left for that reading. A thread is
// read to its end, page by page.
import { startTransition, useCallback, useEffect, useRef, useState } from "react";

import { callMethod, list, nextCursor } from "./api";
import { keepPage, keptFrom, keptPage, letGoOfPage } from "./keptPages";
import type { RawMessage, Thread } from "./raw";
import type { ShownMessage } from "./Message";

const PAGE = "50";
/** How many messages are read before and after the one gone to. */
export const HALF = Number(PAGE) / 2;

// How two message timestamps compare: "1700000000.000100" as numbers.
const at = (ts: string) => Number(ts);

export function useHistory(shown: (raw: RawMessage) => ShownMessage, openID: () => string | undefined) {
  const [messages, setMessages] = useState<ShownMessage[]>([]);
  // Where the page before the oldest shown starts; "" once the conversation's
  // first message is shown, so its welcome can be.
  const [older, setOlder] = useState("");
  const [loaded, setLoaded] = useState(false);
  // Whether newer messages than the newest shown are left to read, after
  // going to an older message.
  const [behind, setBehind] = useState(false);
  const behindRef = useRef(behind);
  behindRef.current = behind;
  const reading = useRef(false);
  const olderRef = useRef(older);
  olderRef.current = older;
  const shownNow = useRef(messages);
  shownNow.current = messages;
  // A read that failed — never shown as no messages: why, where (above the
  // oldest shown, or below the newest), and reading it again.
  // The page read last by around, for where the reader last read: none
  // while one is read, or where it didn't come.
  const lastPage = useRef<RawMessage[] | null>(null);
  const [failure, setFailure] = useState<{ why: string; at: "top" | "bottom"; again: () => void } | null>(null);

  // The conversation whose newest messages are shown, "" while they are read
  // or older ones are: kept as they stand, for when it is opened again.
  const newestOf = useRef("");
  useEffect(() => {
    if (newestOf.current && newestOf.current === openID()) keepPage(newestOf.current, messages);
  }, [messages]);

  /** The conversation's newest page, in place of what was shown — what it
   * last showed, if it was open before, until the page comes; null when
   * it didn't come, or another conversation is open by then. */
  const first = useCallback(
    async (channel: string): Promise<RawMessage[] | null> => {
      newestOf.current = "";
      setMessages([]);
      // The press draws whose conversation it is first; a whole list of
      // messages comes right after, and gives way to another press.
      startTransition(() => setMessages(keptPage(channel)));
      setBehind(false);
      setOlder("");
      setLoaded(false);
      setFailure(null);
      const answer = await callMethod("conversations.history", { channel, limit: PAGE });
      if (openID() !== channel) return null;
      if (!answer.ok) {
        // Not the reader's to read any more: nothing of it stays.
        if (answer.error === "channel_not_found") {
          letGoOfPage(channel);
          setMessages([]);
        }
        setFailure({ why: answer.error, at: "top", again: () => void first(channel) });
        return null;
      }
      const page = (list<RawMessage>(answer, "messages") ?? []).reverse();
      newestOf.current = channel;
      setMessages(page.map(shown));
      setOlder(nextCursor(answer));
      setBehind(false);
      setLoaded(answer.ok);
      return page;
    },
    [shown, openID],
  );

  /** The messages up to one (it too) and those after it, in place of what
   * was shown (meanwhile, what is given); whether it was found. */
  const around = useCallback(
    async (channel: string, ts: string, meanwhile: ShownMessage[] = []): Promise<boolean> => {
      lastPage.current = null;
      newestOf.current = "";
      setMessages([]);
      if (meanwhile.length > 0) startTransition(() => setMessages(meanwhile));
      setBehind(false);
      setOlder("");
      setLoaded(false);
      setFailure(null);
      const half = String(HALF);
      const [upTo, after] = await Promise.all([
        callMethod("conversations.history", { channel, latest: ts, inclusive: "true", limit: half }),
        callMethod("conversations.history", { channel, oldest: ts, limit: half }),
      ]);
      if (openID() !== channel) return false;
      if (!upTo.ok || !after.ok) {
        setFailure({ why: upTo.ok ? (after.ok ? "" : after.error) : upTo.error, at: "top", again: () => void around(channel, ts) });
        return false;
      }
      const page = [...(list<RawMessage>(upTo, "messages") ?? []).reverse(), ...(list<RawMessage>(after, "messages") ?? []).reverse()];
      lastPage.current = page;
      newestOf.current = after.has_more === true ? "" : channel;
      setMessages(page.map(shown));
      setOlder(nextCursor(upTo));
      setBehind(after.has_more === true);
      setLoaded(upTo.ok);
      return page.some((message) => message.ts === ts);
    },
    [shown, openID],
  );

  /** The messages around where the reader last read, read in place of what
   * was shown; the first one after it ("" for none), null when they didn't
   * come or another conversation is open by then. */
  const fromRead = useCallback(
    async (channel: string, read: string): Promise<string | null> => {
      await around(channel, read, keptFrom(channel, read, HALF));
      const page = lastPage.current;
      return page && (page.find((message) => Number(message.ts) > Number(read))?.ts ?? "");
    },
    [around],
  );

  /** The page after the newest shown, put below it. */
  const loadNewer = useCallback(async () => {
    const channel = openID();
    const newest = shownNow.current[shownNow.current.length - 1];
    if (!channel || !newest || !behindRef.current || reading.current) return;
    reading.current = true;
    try {
      setFailure(null);
      const answer = await callMethod("conversations.history", { channel, oldest: newest.ts, limit: PAGE });
      if (openID() !== channel) return;
      if (!answer.ok) {
        setFailure({ why: answer.error, at: "bottom", again: () => void loadNewer() });
        return;
      }
      const page = (list<RawMessage>(answer, "messages") ?? []).reverse().map(shown);
      setMessages((now) => [...now, ...page.filter((message) => !now.some((known) => known.ts === message.ts))]);
      setBehind(answer.has_more === true);
    } finally {
      reading.current = false;
    }
  }, [shown, openID]);

  /** A new message from the live line, put below the newest shown — left
   * for reading on while newer ones are still to read. */
  const append = useCallback((message: ShownMessage) => {
    if (behindRef.current) return;
    setMessages((now) => (now.some((known) => known.ts === message.ts) ? now : [...now, message]));
  }, []);

  /** The page before the oldest shown, put above it. */
  const loadOlder = useCallback(async () => {
    const channel = openID();
    const cursor = olderRef.current;
    if (!channel || !cursor || reading.current) return;
    reading.current = true;
    try {
      setFailure(null);
      const answer = await callMethod("conversations.history", { channel, cursor, limit: PAGE });
      if (openID() !== channel) return;
      if (!answer.ok) {
        setFailure({ why: answer.error, at: "top", again: () => void loadOlder() });
        return;
      }
      const page = (list<RawMessage>(answer, "messages") ?? []).reverse().map(shown);
      setMessages((now) => [...page.filter((message) => !now.some((known) => known.ts === message.ts)), ...now]);
      setOlder(nextCursor(answer));
    } finally {
      reading.current = false;
    }
  }, [shown, openID]);

  /** The newest page again, after the live line was down: new messages,
   * edits, reactions and deletions in it replace what was shown from its
   * oldest on; when more came than a page holds, the page stands alone and
   * what came before it is read on scrolling up. */
  const catchUp = useCallback(async () => {
    const channel = openID();
    // Further on than what is shown, the reading on brings it.
    if (!channel || behindRef.current) return;
    const answer = await callMethod("conversations.history", { channel, limit: PAGE });
    if (openID() !== channel || !answer.ok) return;
    const page = (list<RawMessage>(answer, "messages") ?? []).reverse().map(shown);
    const cursor = nextCursor(answer);
    const oldest = page[0];
    const newestShown = shownNow.current[shownNow.current.length - 1];
    if (!cursor || !oldest || !newestShown || at(newestShown.ts) < at(oldest.ts)) {
      setMessages(page);
      setOlder(cursor);
      return;
    }
    setMessages((now) => [...now.filter((message) => at(message.ts) < at(oldest.ts)), ...page]);
  }, [shown, openID]);

  /** The conversation's history changed at once — messages of before came
   * into it, or many went: what is above the oldest shown is read again, and
   * the newest, for those that came among what is shown (a copy of a shared
   * channel brought back from being archived here, filled in). */
  const changed = useCallback(
    async (channel: string) => {
      const oldest = shownNow.current[0];
      if (openID() !== channel) return;
      if (!oldest) return void first(channel);
      const newest = await callMethod("conversations.history", { channel, limit: PAGE });
      if (openID() !== channel) return;
      if (newest.ok) {
        const came = (list<RawMessage>(newest, "messages") ?? []).map(shown);
        setMessages((now) => {
          const fresh = came.filter((message) => at(message.ts) > at(now[0]?.ts ?? "0") && !now.some((known) => known.ts === message.ts));
          return fresh.length > 0 ? [...now, ...fresh].sort((a, b) => at(a.ts) - at(b.ts)) : now;
        });
      }
      if (olderRef.current) return;
      const answer = await callMethod("conversations.history", { channel, latest: oldest.ts, limit: PAGE });
      if (openID() !== channel || !answer.ok) return;
      const page = (list<RawMessage>(answer, "messages") ?? []).reverse().map(shown);
      setMessages((now) => [...page.filter((message) => !now.some((known) => known.ts === message.ts)), ...now]);
      setOlder(nextCursor(answer));
    },
    [shown, openID, first],
  );

  return { messages, setMessages, changed, start: loaded && !older, behind, failure, loadOlder, loadNewer, first, around, fromRead, append, catchUp };
}

/** A thread from its parent to its last reply, page by page — with why it
 * stopped, should a page after the first fail (never shown as the whole
 * thread); null with why when not even its first page could be read. What
 * was read so far is told page by page while more is left (soFar). */
export async function readThread(
  channel: string,
  ts: string,
  shown: (raw: RawMessage) => ShownMessage,
  soFar?: (thread: Thread) => void,
): Promise<{ thread: Thread | null; why?: string }> {
  const all: RawMessage[] = [];
  let cursor = "";
  let why: string | undefined;
  do {
    const answer = await callMethod("conversations.replies", { channel, ts, ...(cursor ? { cursor } : {}) });
    if (!answer.ok) {
      why = answer.error;
      break;
    }
    all.push(...(list<RawMessage>(answer, "messages") ?? []).filter((message) => !all.some((known) => known.ts === message.ts)));
    cursor = nextCursor(answer);
    if (cursor && all.length > 0) soFar?.({ parent: shown(all[0]!), replies: all.slice(1).map(shown), reading: true });
  } while (cursor);
  const page = all.map(shown);
  if (page.length === 0) return { thread: null, why };
  return { thread: { parent: page[0], replies: page.slice(1), stopped: why }, why };
}
