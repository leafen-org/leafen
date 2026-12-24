// The lines a channel's reminders write there — one was set, one came —, in
// each reader's own language, from what the server tells of them in the
// lines' metadata (reminders_channel.go). Their own words, in the setter's
// language, are for apps and wherever a message is read as words alone.
import type { ReminderSet } from "./remindersWire.generated";
import { sayWhen } from "./remindSay";
import { messengerLanguage, type Words } from "./words";
import { noted } from "./namesSaid";

export type ReminderSaid = { what: string; set?: ReminderSet };

/** What a message's metadata tells of a reminder, if it is such a line. */
export function reminderOf(metadata: unknown): ReminderSaid | undefined {
  const about = metadata as { event_type?: string; event_payload?: Partial<ReminderSet> } | undefined;
  const { text, time, zone, recurrence } = about?.event_payload ?? {};
  if (typeof text !== "string") return undefined;
  if (about?.event_type === "slack_system.reminders.posted_in_channel") return { what: text };
  if (about?.event_type !== "reminder_set" || typeof time !== "number") return undefined;
  return { what: text, set: { text, time, zone: zone ?? "", recurrence } };
}

/** A zone's name in the reader's language; "" for one the browser doesn't know. */
function zoneSaid(zone: string, at: Date): string {
  try {
    return new Intl.DateTimeFormat(messengerLanguage(), { timeZone: zone, timeZoneName: "long" }).formatToParts(at).find((part) => part.type === "timeZoneName")?.value ?? "";
  } catch {
    return "";
  }
}

/** The line, written at a time: a day it names is from then. */
export function ReminderLine({ t, said, written }: { t: Words; said: ReminderSaid; written: Date }) {
  if (!said.set) return <span>{t("remindLineCame", { what: said.what })}</span>;
  const at = new Date(said.set.time * 1000);
  const zone = zoneSaid(said.set.zone, at);
  const when = sayWhen(t, at, said.set.recurrence, { now: written, zone: zone ? said.set.zone : undefined });
  return <span>{t("remindLineSet", { what: said.what, when: zone ? noted(when, zone) : when })}</span>;
}
