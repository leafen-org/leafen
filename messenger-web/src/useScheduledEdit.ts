// Editing a scheduled message, as Slack's: it opens its conversation as a
// "new message" view of it, its words in the box; the box's ✓ keeps the
// changes for the same time, its ▾ sends it now or keeps it as a draft.
// Opening another conversation leaves it as it was.
import { useState } from "react";

import { broadcast } from "./liveBus";
import { callMethod, failure } from "./api";
import type { Conversation } from "./Frame";
import { scheduledBlocks, type Scheduled } from "./Outbox";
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
  reload: (channel?: string) => Promise<void>;
  saveDraft: (channel: string, thread: string, text: string, blocks: string) => Promise<boolean>;
}) {
  const [item, setItem] = useState<Scheduled | null>(null);
  const unschedule = (it: Scheduled) => callMethod("chat.deleteScheduledMessage", { channel: it.channel, scheduled_message_id: it.id });
  // Each answers what went wrong (null when it went), the box kept when it
  // did: the new place first, the scheduled message let go only once the
  // server has it there. Where it couldn't be let go, both are there: said,
  // and shown among the scheduled, so the old one is taken away by hand
  // rather than going out beside the new.
  const finish = async (it: Scheduled, then: () => Promise<string | null>): Promise<string | null> => {
    // One whose time has come is the server's to send.
    if (it.at.getTime() <= Date.now()) {
      setItem(null);
      await o.reload(it.channel);
      return "already_sent";
    }
    const why = await then();
    if (why) return why;
    const gone = await unschedule(it);
    setItem(null);
    await o.reload(it.channel);
    if (!gone.ok && gone.error !== "invalid_scheduled_message_id") broadcast({ type: "refused", why: "still_scheduled" });
    return null;
  };
  const editing = item
    ? {
        onSave: (text: string, blocks: string) =>
          finish(item, async () =>
            failure(
              await callMethod("chat.scheduleMessage", {
                channel: item.channel,
                text,
                blocks,
                post_at: String(Math.floor(item.at.getTime() / 1000)),
                ...(item.thread ? { thread_ts: item.thread } : {}),
              }),
            ),
          ),
        onSendNow: (text: string, blocks: string) =>
          finish(item, async () =>
            failure(
              await callMethod("chat.postMessage", {
                channel: item.channel,
                text,
                blocks,
                client_msg_id: crypto.randomUUID(),
                ...(item.thread ? { thread_ts: item.thread } : {}),
              }),
            ),
          ),
        onToDraft: (text: string, blocks: string) =>
          finish(item, async () => ((await o.saveDraft(item.channel, item.thread ?? "", text, blocks)) ? null : "network")),
      }
    : undefined;
  const blocks = item
    ? (scheduledBlocks(item) ? item.blocks : [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: item.text }] }] }])
    : undefined;
  return {
    start: async (it: Scheduled) => {
      const place = o.placeOf(it.channel);
      if (!place) return;
      await o.open(place);
      setItem(it);
    },
    clear: () => setItem(null),
    frame: item && editing ? { id: item.id, saved: savedWords(o.t, o.language, item.created), blocks, editing } : undefined,
  };
}
