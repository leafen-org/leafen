// Editing a scheduled message: it opens its conversation as a "new message"
// view of it, its words and files in the box — a reply's in its thread's box,
// open beside —; the box's ✓ keeps the changes for the same
// time, its ▾ sends it now or keeps it as a draft. Opening another conversation
// leaves it as it was.
import { useState } from "react";

import { broadcast } from "./liveBus";
import { failure } from "./api";
import type { Conversation } from "./Frame";
import { itsTime, scheduleAnew, scheduledBlocks, sendScheduledNow, unschedule, type Said, type Scheduled } from "./scheduled";
import type { WaitingFile } from "./waitingFiles";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";

/** When it was saved, as the view's head says: its time today, "어제", else its day. */
function savedWords(t: Words, language: string, seconds?: number): string {
  if (!seconds) return "";
  const at = new Date(seconds * 1000);
  const now = new Date();
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  if (at.toDateString() === now.toDateString()) return new Intl.DateTimeFormat(language, clockShape()).format(at);
  if (at.toDateString() === yesterday.toDateString()) return t("yesterday");
  return new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at);
}

export function useScheduledEdit(o: {
  t: Words;
  language: string;
  open: (conversation: Conversation) => Promise<void>;
  placeOf: (channel: string) => Conversation | null;
  // Opens a conversation at a thread in it, the thread beside.
  openThread: (channel: string, ts: string) => void;
  reload: () => Promise<void>;
  // Opens the page of the scheduled messages.
  toList: () => void;
  saveDraft: (channel: string, thread: string, text: string, blocks: string, files: WaitingFile[]) => Promise<boolean>;
}) {
  const [item, setItem] = useState<Scheduled | null>(null);
  // Each answers what went wrong (null when it went), the box kept when it did.
  const finish = async (it: Scheduled, then: () => Promise<string | null>): Promise<string | null> => {
    if (itsTime(it)) {
      setItem(null);
      await o.reload();
      return "already_sent";
    }
    const why = await then();
    if (why) return why;
    setItem(null);
    await o.reload();
    return null;
  };
  const editing = item
    ? {
        // Saved, the scheduled messages show it among them.
        onSave: async (said: Said) => {
          const why = await finish(item, async () => failure(await scheduleAnew(item, said)));
          if (!why) o.toList();
          return why;
        },
        onSendNow: (said: Said) => finish(item, () => sendScheduledNow(item, said)),
        // The draft first, the scheduled message let go only once the server has it there. Where it couldn't be let go,
        // both are there: said, and shown among the scheduled, so the old one is taken away by hand rather than going
        // out beside the draft.
        onToDraft: ({ text, blocks, files }: Said) =>
          finish(item, async () => {
            if (!(await o.saveDraft(item.channel, item.thread ?? "", text, blocks ?? "", files))) return "network";
            const gone = await unschedule(item);
            if (!gone.ok && gone.error !== "invalid_scheduled_message_id") broadcast({ type: "refused", why: "still_scheduled" });
            return null;
          }),
      }
    : undefined;
  const blocks = item && (item.text.trim() || !item.files.length)
    ? (scheduledBlocks(item) ? item.blocks : [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: item.text }] }] }])
    : undefined;
  return {
    start: async (it: Scheduled) => {
      const place = o.placeOf(it.channel);
      if (!place) return;
      if (it.thread) o.openThread(it.channel, it.thread);
      else await o.open(place);
      setItem(it);
    },
    clear: () => setItem(null),
    // A reply edited in its thread's box goes with it.
    closed: () => setItem((now) => (now?.thread ? null : now)),
    frame: item && editing ? { id: item.id, thread: item.thread, broadcast: item.broadcast, saved: savedWords(o.t, o.language, item.created), blocks, files: item.files, editing } : undefined,
  };
}
