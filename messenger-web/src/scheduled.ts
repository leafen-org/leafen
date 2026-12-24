// A message waiting to be sent at a time, and what is done with it from the
// page of drafts and sent (Outbox.tsx) and as it is edited (useScheduledEdit.ts).
// Written anew or for another time it takes its own place on the server in one
// step, and sent now it goes as it waits, so what it goes with — its files,
// what it forwards — goes on with it.
import { callMethod, failure } from "./api";
import { waitingArgs, type WaitingFile } from "./waitingFiles";

export type Scheduled = { id: string; channel: string; at: Date; text: string; blocks?: unknown; files: WaitingFile[]; created?: number;
  // The thread it answers in, and whether it goes to the conversation too.
  thread?: string; broadcast?: boolean };
/** Where one goes. */
export type To = { channel: string; thread?: string; broadcast?: boolean };
/** Those waiting at each place ("channel|thread"): when the first goes, and how many there are. */
export type WaitingAt = Record<string, { at: Date; count: number }>;
export function waitingAt(all: Scheduled[]): WaitingAt {
  const places: WaitingAt = {};
  for (const { channel, thread, at } of all) {
    const place = `${channel}|${thread ?? ""}`, there = places[place];
    places[place] = { at: there && there.at < at ? there.at : at, count: (there?.count ?? 0) + 1 };
  }
  return places;
}
/** What a scheduled message says and goes with, as it is written anew. */
export type Said = { text: string; blocks?: string; files: WaitingFile[]; broadcast?: boolean };

/** A scheduled message's rich text blocks to send again, when it has any. */
export function scheduledBlocks(item: { blocks?: unknown }): string | undefined {
  return Array.isArray(item.blocks) && item.blocks.length > 0 ? JSON.stringify(item.blocks) : undefined;
}
export const saidOf = (item: Scheduled): Said => ({ text: item.text, blocks: scheduledBlocks(item), files: item.files });

const at = (date: Date) => String(Math.floor(date.getTime() / 1000));

/** Has words and files sent at a time, in the place of one waiting there where that is given. */
export const scheduleAt = ({ channel, thread, broadcast }: To, said: Said, when: Date, replaces?: string) =>
  callMethod("chat.scheduleMessage", {
    channel, text: said.text, ...(said.blocks ? { blocks: said.blocks } : {}), ...(replaces ? { replaces, forwards: "[]" } : {}), ...waitingArgs(said.files), post_at: at(when),
    ...(thread ? { thread_ts: thread, reply_broadcast: String(Boolean(broadcast)) } : {}),
  });

/** The same message, saying something else or at another time. */
export const scheduleAnew = (item: Scheduled, said: Said = saidOf(item), when: Date = item.at) => scheduleAt({ ...item, broadcast: said.broadcast ?? item.broadcast }, said, when, item.id);

export const unschedule = (item: Scheduled) => callMethod("chat.deleteScheduledMessage", { channel: item.channel, scheduled_message_id: item.id });

/** Sends one now, first saying what was written over it where that is given; why it couldn't, null when it went. */
export async function sendScheduledNow(item: Scheduled, said?: Said): Promise<string | null> {
  let id = item.id;
  if (said) {
    const anew = await scheduleAnew(item, said);
    if (!anew.ok) return anew.error;
    id = anew.scheduled_message_id;
  }
  return failure(await callMethod("chat.sendScheduledMessage", { channel: item.channel, scheduled_message_id: id }));
}

/** One whose time has come is the server's to send, and nothing is done with it here. */
export const itsTime = (item: Pick<Scheduled, "at">) => item.at.getTime() <= Date.now();
