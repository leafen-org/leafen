// What the reader has marked, read from the server: the open
// conversation's pins, their saved items, and everything they have
// scheduled (with the first for the open conversation's banner).
import { useCallback, useRef, useState } from "react";

import { callMethod, list } from "./api";
import type { Scheduled } from "./Outbox";
import { tellSavedFiles } from "./SavedFiles";
import type { RawMessage } from "./raw";
import type { ShownMessage } from "./Message";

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
    const items = list<{ message: RawMessage; created_by?: string }>(answer, "items");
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
  const loadSaved = useCallback(async () => {
    const answer = await callMethod("stars.list");
    const items = list<{ channel: string; message?: RawMessage }>(answer, "items");
    if (!items) {
      later("saved", () => void loadSaved());
      return;
    }
    // Files saved are listed by themselves (SavedFiles).
    const messages = items.filter((item): item is { channel: string; message: RawMessage } => Boolean(item.message));
    tellSavedFiles(items.length - messages.length);
    setSaved(messages.map((item) => ({ ...shownRef.current(item.message), saved: true, channel: item.channel, channelName: item.channel })));
  }, []);
  return { pinned, saved, scheduledAll, scheduledHere, loadPins, loadScheduled, loadSaved };
}
