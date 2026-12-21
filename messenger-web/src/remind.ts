// "/remind", as Slack's: for oneself or a whole channel — "/remind me
// to stretch in 2 hours", "/remind #team standup tomorrow at 9am" —, never
// for someone else; "/remind list" lists a channel's. What it says back is
// Slackbot's, shown to the one who typed it alone (ReminderNote.tsx).
import { callMethod } from "./api";
import type { LiveEvent } from "./live";
import { clockShape, reminderClock } from "./myPrefs";
import type { Conversation } from "./Frame";
import { messengerLanguage, type Words } from "./words";

/** What a reminder note shows beside its words. */
export type ReminderNote =
  | { kind: "set"; reminder: string; channel: string; name: string }
  | { kind: "list"; channel: string; name: string; reminders: { id: string; text: string; time: number }[] }
  // Slackbot's word to one alone in a channel (AloneNote.tsx).
  | { kind: "alone"; channel: string; name: string }
  // Someone mentioned who isn't in the channel, to add (OutsideNote.tsx).
  | { kind: "outside"; channel: string; users: string[]; thread?: string }
  // A share link made for other organizations, to copy again (ShareLink.tsx).
  | { kind: "shareLink"; url: string };

type At = { t: Words; current: Conversation | null; channels: { id: string; name: string }[] };

const UNITS: [RegExp, number][] = [[/^(minute|min|분)/, 60], [/^(hour|hr|시간)/, 3600], [/^(day|일)/, 86400], [/^(week|주)/, 604800]];

/** The time said at the end of a reminder's words, and the words before it;
 * null when none is said. */
export function whenSaid(said: string, now = new Date()): { at: Date; what: string } | null {
  const text = said.trim();
  const after = /(?:^|\s)(?:in\s+)?(\d+|an?|one)\s*(minutes?|mins?|hours?|hrs?|days?|weeks?|분|시간|일|주)(?:\s*(?:후|뒤)에?)?$/i.exec(text);
  if (after && (/^in\s/i.test(after[0].trim()) || /[후뒤]/.test(after[0]) || /^\d/.test(after[1]!) && /[a-z]/i.test(after[2]!))) {
    const count = /^\d+$/.test(after[1]!) ? Number(after[1]) : 1;
    const unit = UNITS.find(([shape]) => shape.test(after[2]!.toLowerCase()))![1];
    return { at: new Date(now.getTime() + count * unit * 1000), what: text.slice(0, after.index).trim() };
  }
  const clock = /(?:^|\s)(tomorrow|내일)?\s*(?:at\s+)?(?:(오전|오후)\s*)?(\d{1,2})(?::(\d{2})|시(?:\s*(\d{1,2})분)?)?\s*(am|pm)?에?$/i.exec(text);
  const plainDay = /(?:^|\s)(tomorrow|내일)$/i.exec(text);
  if (clock && (clock[2] || clock[4] || clock[6] || /시/.test(clock[0]) || /\bat\s/i.test(clock[0]))) {
    let hour = Number(clock[3]);
    const minute = Number(clock[4] ?? clock[5] ?? 0);
    if (hour > 23 || minute > 59) return null;
    if (/^(pm|오후)$/i.test(clock[6] ?? clock[2] ?? "") && hour < 12) hour += 12;
    if (/^(am|오전)$/i.test(clock[6] ?? clock[2] ?? "") && hour === 12) hour = 0;
    const at = new Date(now.getFullYear(), now.getMonth(), now.getDate(), hour, minute);
    if (clock[1] || at <= now) at.setDate(at.getDate() + 1);
    return { at, what: text.slice(0, clock.index).trim() };
  }
  if (plainDay) {
    const at = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, ...reminderClock());
    return { at, what: text.slice(0, plainDay.index).trim() };
  }
  return null;
}

/** A day and time as a reminder says it: "오늘 오전 7:29". */
export function dayAndTime(t: Words, due: Date, now = new Date()): string {
  const language = messengerLanguage();
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  const day = due.toDateString() === now.toDateString() ? t("todayWord")
    : due.toDateString() === tomorrow.toDateString() ? t("tomorrowWord")
    : new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(due);
  return t("remindDayTime", { day, time: new Intl.DateTimeFormat(language, clockShape()).format(due) });
}

// Where words for the reader alone go: the screen's own handling of live
// events (useSlash.ts sets it), so they are drawn as the server's are.
let shown: ((event: LiveEvent) => void) | null = null;
export const showAloneWith = (show: (event: LiveEvent) => void) => void (shown = show);

/** Says something to the one who typed it alone, in the open conversation, or in a thread of it. */
export function sayAlone(channel: string, text: string, note?: ReminderNote, thread?: string) {
  shown?.({ type: "message", subtype: "ephemeral", is_ephemeral: true, channel, ts: (Date.now() / 1000).toFixed(6), user: "", text, note, ...(thread ? { thread_ts: thread } : {}) });
}

/** Says something to the reader alone in blocks of rich text, its text as it reads plain. */
export function sayAloneBlocks(channel: string, text: string, blocks: unknown[]) {
  shown?.({ type: "message", subtype: "ephemeral", is_ephemeral: true, channel, ts: (Date.now() / 1000).toFixed(6), user: "", text, blocks });
}

/** Takes away a note said to the reader alone. */
export const unsay = (ts: string) => shown?.({ type: "ephemeral_gone", ts });

/** The channel's reminders to come, said as Slackbot's list. */
export async function listReminders(t: Words, channel: string, name: string): Promise<string | null> {
  const answer = await callMethod("reminders.list", { channel });
  if (!answer.ok) return answer.error;
  const reminders = (answer.reminders as { id: string; text: string; time: number }[]) ?? [];
  sayAlone(channel, reminders.length ? t("remindInChannel") : t("remindNoneHere"), { kind: "list", channel, name, reminders });
  return null;
}

/** Runs "/remind" with what was typed after it. */
export async function remind(rest: string, at: At): Promise<string | null> {
  const { t } = at;
  const here = at.current?.id ?? "";
  const words = rest.trim();
  if (!words || /^help$/i.test(words)) return (sayAlone(here, t("remindHelp")), null);
  if (/^(list|목록)$/i.test(words)) {
    return at.current?.kind === "channel" ? listReminders(t, here, at.current.name) : (sayAlone(here, t("remindListHint")), null);
  }
  const [first = "", ...others] = words.split(/\s+/);
  const body = others.join(" ");
  // Someone else: Slack takes none for another person.
  if (/^(<@[A-Z0-9]+(\|[^>]*)?>|@\S+)$/.test(first) && !/^@me$/i.test(first)) return (sayAlone(here, t("remindNotOthers")), null);
  const channelID = /^<#([A-Z0-9]+)(?:\|[^>]*)?>$/.exec(first)?.[1]
    ?? (first.startsWith("#") ? at.channels.find((one) => one.name === first.slice(1).toLowerCase())?.id : undefined);
  const forMe = /^(me|나|나에게|@me)$/i.test(first);
  if (!forMe && !channelID) return first.startsWith("#") ? "channel_not_found" : (sayAlone(here, t("remindHelp")), null);
  const when = whenSaid(body);
  if (!when || !when.what) return (sayAlone(here, t("remindNotUnderstood")), null);
  const what = when.what.replace(/^(to|that)\s+/i, "").replace(/^["“](.*)["”]$/, "$1");
  const args: Record<string, string> = { text: what, time: String(Math.floor(when.at.getTime() / 1000)) };
  if (channelID) args.channel = channelID;
  const answer = await callMethod("reminders.add", args);
  if (!answer.ok) return answer.error;
  const reminder = (answer.reminder as { id: string }).id;
  const name = at.channels.find((one) => one.id === channelID)?.name ?? "";
  const said = channelID ? t("remindSetChannel", { what, channel: name, when: dayAndTime(t, when.at) }) : t("remindSetMe", { what, when: dayAndTime(t, when.at) });
  sayAlone(here, said, channelID ? { kind: "set", reminder, channel: channelID, name } : undefined);
  return null;
}
