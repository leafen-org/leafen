// What the reader has marked, read from the server: the open
// conversation's pins, their saved messages (a page at a time, with how
// many there are), and everything they have scheduled (with the first for
// the open conversation's banner).
import { useCallback, useRef, useState } from "react";

import { callMethod, list, nextCursor } from "./api";
import type { Scheduled } from "./Outbox";
import type { PinnedItem } from "./pinsWire.generated";
import type { SavedItem } from "./starsWire.generated";
import { readSavedFiles } from "./SavedFiles";
import type { RawMessage } from "./raw";
import type { ShownMessage } from "./Message";

/** How many saved messages a page holds. */
const SAVED_PAGE = 50;

export function useMarks(shown: (raw: RawMessage) => ShownMessage, openID: () => string | undefined) {
  const [pinned, setPinned] = useState<ShownMessage[]>([]);
  const [saved, setSaved] = useState<(ShownMessage & { channelName: string; channel: string })[]>([]);
  const [scheduledAll, setScheduledAll] = useState<Scheduled[]>([]);
  const [scheduledHere, setScheduledHere] = useState<{ at: Date } | null>(null);
  const shownRef = useRef(shown);
  shownRef.current = shown;
  // A read that fails leaves what was shown and is tried again in a while,
  // once however often it failed.
  const retries = useRef(new Map<string, number>());
  const later = (key: string, again: () => void) => {
    if (!retries.current.has(key)) retries.current.set(key, window.setTimeout(() => (retries.current.delete(key), again()), 3000));
  };
  const loadPins = useCallback(async (channel: string) => {
    const answer = await callMethod("pins.list", { channel });
    // The reader went on to another conversation meanwhile.
    if (openID() !== channel) return;
    const items = list<Omit<PinnedItem, "message"> & { message: RawMessage }>(answer, "items");
    if (!items) {
      setPinned([]);
      later(`pins ${channel}`, () => channel === openID() && void loadPins(channel));
      return;
    }
    setPinned(items.map((item) => ({ ...shownRef.current(item.message), pinnedBy: item.created_by ?? "" })));
  }, []);
  const loadScheduled = useCallback(async (channel?: string) => {
    const answer = await callMethod("chat.scheduledMessages.list");
    const items = list(answer, "scheduled_messages");
    if (!items) {
      later("scheduled", () => void loadScheduled(openID()));
      return;
    }
    const all = items.map(
      (item) => ({
        id: item.id,
        channel: item.channel_id,
        thread: item.thread_ts,
        at: new Date(item.post_at * 1000),
        text: item.text,
        blocks: item.blocks,
        created: item.date_created,
      }),
    );
    setScheduledAll(all);
    const first = all.find((item) => item.channel === (channel ?? openID()));
    setScheduledHere(first ? { at: first.at } : null);
  }, []);
  // The saved messages a page at a time, the newest saved first: what is
  // shown is read again as a whole as anything changes, and the next page as
  // the list's end comes into view (SavedPage). The files are read apart.
  const [savedTotal, setSavedTotal] = useState(0);
  const [savedEnd, setSavedEnd] = useState({ left: false, reading: false, why: "" });
  const savedNext = useRef("");
  const savedShown = useRef(0);
  const reading = useRef(false);
  type SavedRaw = Omit<SavedItem, "message" | "file"> & { message?: RawMessage };
  const savedOf = (items: SavedRaw[]) => items
    .filter((item): item is SavedRaw & { channel: string; message: RawMessage } => Boolean(item.message && item.channel))
    .map((item) => ({ ...shownRef.current(item.message), saved: true, channel: item.channel, channelName: item.channel }));
  const loadSaved = useCallback(async () => {
    readSavedFiles();
    const asked = savedNext.current;
    const answer = await callMethod("stars.list", { types: "message", limit: String(Math.max(SAVED_PAGE, savedShown.current)) });
    const items = list<SavedRaw>(answer, "items");
    if (!items) {
      later("saved", () => void loadSaved());
      return;
    }
    // A page read on meanwhile is read again with this.
    if (savedNext.current !== asked) return void loadSaved();
    const messages = savedOf(items);
    savedNext.current = nextCursor(answer);
    savedShown.current = messages.length;
    setSavedTotal(Number((answer.paging as { total?: number } | undefined)?.total) || messages.length);
    setSavedEnd({ left: savedNext.current !== "", reading: false, why: "" });
    setSaved(messages);
  }, []);
  const loadMoreSaved = useCallback(async () => {
    const cursor = savedNext.current;
    if (!cursor || reading.current) return;
    reading.current = true;
    setSavedEnd((end) => ({ ...end, reading: true, why: "" }));
    const answer = await callMethod("stars.list", { types: "message", limit: String(SAVED_PAGE), cursor });
    reading.current = false;
    // Read again from the first meanwhile: this page is of the list before.
    if (savedNext.current !== cursor) return;
    const items = list<SavedRaw>(answer, "items");
    if (!items) return setSavedEnd({ left: true, reading: false, why: answer.ok ? "" : answer.error });
    savedNext.current = nextCursor(answer);
    const more = savedOf(items);
    setSavedEnd({ left: savedNext.current !== "", reading: false, why: "" });
    setSaved((old) => {
      const all = [...old, ...more.filter((one) => !old.some((was) => was.channel === one.channel && was.ts === one.ts))];
      savedShown.current = all.length;
      return all;
    });
  }, []);
  const savedRead = { ...savedEnd, next: () => void loadMoreSaved(), again: () => void loadMoreSaved() };
  return { pinned, saved, savedTotal, savedRead, scheduledAll, scheduledHere, loadPins, loadScheduled, loadSaved };
}
