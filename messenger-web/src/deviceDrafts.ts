// What is written in the messenger's boxes, kept on this device too until the
// server has it, as Slack's web keeps a person's drafts in the browser: words
// written while the server couldn't be reached — the network down, or
// something in the way answering in its place — are in their box when the
// messenger opens again, and go to the server as the draft they are. Kept
// under the account signed in (shared-web/writtenHere.ts), so another signed
// in here never reads them, and gone with a sign-out by hand wherever it is
// done (shared-web/keptByServices.ts).
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { changeWritten, readWritten, type Written } from "@leafen/shared-web/writtenHere";

import { callMethod, pageReader, type SlackAnswer } from "./api";
import { joinWords } from "./joinedWords";
import { richBlocks, type RichElement } from "./richtext";
import type { SentFile } from "./unansweredSends";
import type { WaitingFile } from "./useAttachments";

/** Words at a place (its conversation and thread) the server may not have:
 * when they were written here, and when the draft there last changed as this
 * device knew it then (its last_updated_ts, 0 for none). */
export type Held = { text: string; blocks: string; files?: WaitingFile[]; at: number; seen: number };

const NAME = "leafen-messenger-offline-drafts";
// Theirs who wrote them, whoever is signed in here by now; signed out by hand, nothing more is kept.
const whose = () => (loadSession() ? pageReader() : "");

/** What is kept here, place by place. */
export async function heldHere(): Promise<Record<string, Held>> {
  const id = whose();
  return id ? readWritten<Held>(NAME, id) : {};
}

// Changes made one after another, each on the disk once done; a browser that keeps nothing has the server's copy alone.
function write(change: (all: Written<Held>) => void): Promise<boolean> {
  const id = whose();
  return id ? changeWritten<Held>(NAME, id, change) : Promise.resolve(false);
}

/** Keeps the words at a place here, in place of what was kept there. */
export function hold(place: string, held: Held): Promise<boolean> {
  return write((all) => void (all[place] = held));
}

// When each place's draft on the server last changed as the screens know it (useDrafts.ts), for words kept as typed.
let seenThere: (place: string) => number = () => 0;

/** Says where the drafts on the server stand as the screens know them. */
export function knowDrafts(seen: (place: string) => number): void {
  seenThere = seen;
}

/** Keeps the words in a box here as they are typed, at once — a browser
 * killed the moment after a key has them —, the server's draft following a
 * moment after (useBoxDraft.ts); an emptied box keeps none. */
export function holdTyped(place: string, text: string, blocks: string, files: WaitingFile[]): Promise<boolean> {
  if (!text.trim() && !files.length) return letGo(place);
  return hold(place, { text, blocks, files, at: Date.now(), seen: seenThere(place) });
}

/** Keeps the words and files of a message that wasn't sent as its box's again, above what is put there since, till the
 * box has them and keeps them itself; whether they are on the disk. */
export function holdGivenBack(place: string, text: string, blocks = "", sent: SentFile[] = []): Promise<boolean> {
  return write((all) => {
    const since = all[place], there = since?.files ?? [];
    const back = sent.filter((file) => !there.some((one) => one.id === file.id)).map(asWaiting);
    const same = since?.text.trim() === text.trim();
    if (since && same && back.length === 0) return;
    const words = !since?.text.trim() || same ? { text, blocks } : text.trim() ? joined({ text, blocks: parsedBlocks(blocks) }, since.text, since.blocks) : { text: since.text, blocks: since.blocks };
    all[place] = { ...words, files: [...back, ...there], at: Date.now(), seen: seenThere(place) };
  });
}

/** A file a message went with, as a draft keeps it. */
export const asWaiting = ({ id, name, size, media, thumb }: SentFile): WaitingFile => ({ id, name, size, ...(media && { media }), ...(thumb && { thumb }) });

/** Lets go of the words kept at a place — with `upTo`, only words written by
 * then: the server has them. */
export function letGo(place: string, upTo = Infinity): Promise<boolean> {
  return write((all) => {
    if (all[place] && all[place].at <= upTo) delete all[place];
  });
}

/** Lets go of everything kept here: the account is signing out, and what
 * couldn't be sent was let go. */
export function forgetHeld(): Promise<boolean> {
  return write((all) => Object.keys(all).forEach((place) => delete all[place]));
}

// A draft's rich text, or its words as one line where it has none.
function elementsOf(text: string, blocks: unknown): RichElement[] {
  const elements = richBlocks(blocks).flatMap((block) => block.elements);
  return elements.length || !text ? elements : [{ type: "rich_text_section", elements: [{ type: "text", text }] }];
}

// Blocks as they are kept, read: none where they can't be, its words alone then.
function parsedBlocks(blocks: string): unknown {
  try {
    return blocks ? JSON.parse(blocks) : [];
  } catch {
    return [];
  }
}

/** Words moved to a place after the draft left there, as the server joins
 * them (a message taken back, a scheduled one made a draft). */
export function joined(draft: { text: string; blocks: unknown } | undefined, text: string, blocks: string): { text: string; blocks: string } {
  if (!draft?.text.trim()) return { text, blocks };
  const elements = joinWords(elementsOf(draft.text, draft.blocks), elementsOf(text, parsedBlocks(blocks)));
  return { text: `${draft.text}\n${text}`, blocks: JSON.stringify([{ type: "rich_text", elements }]) };
}

// Refusals saying the place is gone for good (left, or never one): its words can't go there.
const placeGone = new Set(["channel_not_found", "invalid_destinations"]);
const settled = (answer: SlackAnswer) => answer.ok || placeGone.has(answer.error);

/** Puts the words kept at a place on the server as the draft there; they are
 * let go here once they are there, or the place is gone. */
export async function sendHeld(place: string, held: Held): Promise<SlackAnswer> {
  const [channel = "", thread = ""] = place.split("|");
  const destinations = JSON.stringify([thread ? { channel_id: channel, thread_ts: thread } : { channel_id: channel }]);
  const answer = await callMethod("drafts.create", { destinations, text: held.text, blocks: held.blocks, ...(held.files ? { files: JSON.stringify(held.files) } : {}) });
  if (settled(answer)) letGo(place, held.at);
  return answer;
}

/** Puts everything kept here on the server; whether none of it waits now. */
export async function sendAllHeld(): Promise<boolean> {
  const sent = await Promise.all(Object.entries(await heldHere()).map(([place, held]) => sendHeld(place, held)));
  return sent.every(settled);
}
