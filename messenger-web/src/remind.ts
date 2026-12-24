// "/remind": for oneself or a whole channel — "/remind me to stretch in 2
// hours", "/remind #team standup every weekday at 9am" —, never for someone
// else; "/remind list" lists a channel's, and one's own that come again and
// again. When it is said to come is read by remindWhen.ts; where that isn't
// known for sure, it asks (RemindAsk.tsx). What it says back is the messenger's
// bot's, shown to the one who typed it alone (ReminderNote.tsx).
import { SUPPORTED_LANGUAGES } from "@leafen/shared-web/languages";

import { AT, channelTextOf } from "./channelMark";
import { callMethod } from "./api";
import type { LiveEvent } from "./live";
import { reminderClock } from "./myPrefs";
import type { Conversation } from "./Frame";
import type { ReminderObject } from "./remindersWire.generated";
import { dayNamesIn } from "./remindDayNames";
import { sayWhen } from "./remindSay";
import { aimed, whenSaid, type When } from "./remindWhen";
import type { Words } from "./words";

/** What a reminder note shows beside its words. */
export type ReminderNote =
  // place is the channel the list of its reminders is asked for, by its name.
  | { kind: "set"; reminder: string; channel: string; place?: string }
  | { kind: "list"; channel: string; place?: string; reminders: ReminderObject[]; own: ReminderObject[] }
  // When is it to come? to and name are the channel it is for, if it is for one.
  | ({ kind: "when"; channel: string; what: string } & Aim)
  // The bot's word to one alone in a channel (AloneNote.tsx).
  | { kind: "alone"; channel: string; name: string }
  // Someone mentioned who isn't in the channel, to add (OutsideNote.tsx).
  | { kind: "outside"; channel: string; users: string[]; thread?: string }
  // An app mentioned that isn't, to add for the message (ts) that named it.
  | { kind: "outsideApp"; channel: string; users: string[]; ts: string; thread?: string }
  // A share link made for other organizations, to copy again (ShareLink.tsx).
  | { kind: "shareLink"; url: string };

/** The channel a reminder is for (one's own without one), and the open one's name. */
type Aim = { to?: string; name?: string; place?: string };
type At = { t: Words; current: Conversation | null; channels: { id: string; name: string }[] };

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

/** The reminders to come in a channel (place, its name) and the reader's own
 * that come again and again, said as the bot's list. */
export async function listReminders(t: Words, channel: string, place?: string): Promise<string | null> {
  const [there, mine] = await Promise.all([place === undefined ? null : callMethod("reminders.list", { channel }), callMethod("reminders.list", {})]);
  if (there && !there.ok) return there.error;
  if (!mine.ok) return mine.error;
  const reminders = there?.reminders ?? [], own = mine.reminders.filter((one) => one.recurring);
  const text = reminders.length ? t("remindInChannel") : own.length ? t("remindRepeating") : t(there ? "remindNoneHere" : "remindListHint");
  sayAlone(channel, text, there || own.length ? { kind: "list", channel, place, reminders, own } : undefined);
  return null;
}

/** Sets a reminder and says so in the open conversation, to its setter alone. */
export async function setReminder(t: Words, here: string, { at, what, repeat }: When, { to, name = "", place }: Aim): Promise<string | null> {
  const { timeZone: zone } = Intl.DateTimeFormat().resolvedOptions();
  const answer = await callMethod("reminders.add", {
    text: what,
    time: String(Math.floor(at.getTime() / 1000)),
    ...(repeat ? { recurrence: JSON.stringify({ ...repeat, zone }) } : {}),
    ...(to ? { channel: to } : {}),
  });
  if (!answer.ok) return answer.error;
  const when = sayWhen(t, at, repeat);
  // One's own that comes once is among one's to-dos; the rest are listed, and let go, from here.
  sayAlone(here, to ? channelTextOf(to, t("remindSetChannel", { what, channel: AT, when }), name) : t("remindSetMe", { what, when }), to || repeat ? { kind: "set", reminder: answer.reminder.id, channel: here, place } : undefined);
  return null;
}

/** Runs "/remind" with what was typed after it. */
export async function remind(rest: string, at: At): Promise<string | null> {
  const { t } = at;
  const here = at.current?.id ?? "";
  const place = at.current?.kind === "channel" ? at.current.name : undefined;
  const words = rest.trim();
  if (/^(list|목록)$/i.test(words)) return listReminders(t, here, place);
  const { whom, said } = aimed(words);
  if (!said || /^help$/i.test(words)) return (sayAlone(here, t("remindHelp")), null);
  // Someone else: none is taken for another person.
  if (/^(?:<@|@)/.test(whom)) return (sayAlone(here, t("remindNotOthers")), null);
  const to = /^<#([A-Z0-9]+)/.exec(whom)?.[1] ?? (whom ? at.channels.find((one) => one.name === whom.slice(1).toLowerCase())?.id : undefined);
  if (whom && !to) return "channel_not_found";
  const aim: Aim = { to, name: at.channels.find((one) => one.id === to)?.name, place };
  // The box is empty before the words are read.
  await new Promise((later) => setTimeout(later));
  const plain = (what: string) => what.replace(/^(?:to|that)\s+/i, "").replace(/^["“](.*)["”]$/, "$1");
  const when = whenSaid(said, new Date(), { clock: reminderClock(), names: () => dayNamesIn(SUPPORTED_LANGUAGES) });
  if (!when || !plain(when.what)) return (sayAlone(here, t("remindNotUnderstood"), { kind: "when", channel: here, what: plain(said), ...aim }), null);
  return setReminder(t, here, { ...when, what: plain(when.what) }, aim);
}
