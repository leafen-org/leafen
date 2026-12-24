// What a screen reader is told by its keys: ⌘⌥ and a digit the open
// conversation's last messages, as many as the digit (0 for ten), the oldest
// first, each its sender, its time and its words; ⌘⌥S how much waits unread
// everywhere — the conversations with unread messages, the mentions and the
// unread activity (useShortcuts.ts hears them).
import { sayAloud } from "./act";
import type { ShownMessage } from "./Message";
import { plainLines } from "./mrkdwn";
import type { Words } from "./words";

/** The last messages, said. */
export function sayRecent(o: { t: Words; language: string; messages: ShownMessage[]; names: Record<string, string>; count: number }) {
  const told = o.messages.filter((one) => !one.subtype || one.subtype === "thread_broadcast").slice(-(o.count || 10));
  if (!told.length) return sayAloud(o.t("scNothingRecent"));
  const when = (ts: string) => new Date(Number(ts) * 1000).toLocaleTimeString(o.language, { hour: "numeric", minute: "2-digit" });
  sayAloud(told.map((one) => o.t("scRecentAloud", { who: one.name, when: when(one.ts), words: plainLines(one.text, o.names) })).join("\n"));
}

/** How much waits unread, said. */
export function saySummary(o: { t: Words; unread: Record<string, number>; mentioned: Record<string, number>; activity: number }) {
  const conversations = Object.values(o.unread).filter((count) => count > 0).length;
  const mentions = Object.values(o.mentioned).reduce((sum, count) => sum + Math.max(0, count), 0);
  sayAloud(o.t("scSummarySaid", {
    conversations: o.t("scSummaryTalks", { count: conversations }), mentions: o.t("scSummaryMentions", { count: mentions }), activity: o.activity,
  }));
}
