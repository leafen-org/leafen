// What is written in the messenger's boxes, kept on this device too until the
// server has it: words written while the server couldn't be reached — the
// network down, or something in the way answering in its place — are in their
// box when the messenger opens again, and go to the server as the draft they
// are. Kept under the account signed in (shared-web/writtenHere.ts), so another
// signed in here never reads them, and gone with a sign-out by hand wherever it
// is done (shared-web/keptByServices.ts).
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { changeWritten, readWritten, type Written } from "@leafen/shared-web/writtenHere";

import { callMethod, pageReader, type Answered } from "./api";
import type { DraftAnswer, DraftObject } from "./draftsWire.generated";
import { beside, both, canonical, joinWords } from "./joinedWords";
import { richBlocks, toText, type RichElement } from "./richtext";
import type { SentFile } from "./unansweredSends";
import { keptArgs, waitingIn, type WaitingFile } from "./waitingFiles";

/** Words at a place (its conversation and thread) the server may not have:
 * when they were written here; the draft there as this device knew it then —
 * when it last changed (seen, and as the server writes it: "0" for none), and
 * its words, which these went on from (base) —; and the words sent there
 * from here before these whose answer didn't come (sent), which it may have. */
export type Held = { text: string; blocks: string; files?: WaitingFile[]; at: number; seen: number; version?: string; base?: Kept; sent?: Kept[] };
type Kept = { text: string; blocks: string };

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

// Each place's draft on the server as the screens know it (useDrafts.ts), which words kept here go on from.
let there: (place: string) => { text: string; blocks: unknown; version?: string } | undefined = () => undefined;

/** Says where the drafts on the server stand as the screens know them. */
export function knowDrafts(known: typeof there): void {
  there = known;
}

// What was sent from here as each place's draft, the newest last: the draft
// there may be any of it, its answer lost or still on its way.
const sentThere = new Map<string, Kept[]>();
// Of many unanswered, the first — cut off on its way — and the last few.
const noteSent = (place: string, sent: Kept) => {
  const all = [...(sentThere.get(place) ?? []), sent];
  sentThere.set(place, all.length > 4 ? [all[0]!, ...all.slice(-3)] : all);
};

/** What words kept here go on from, as it stands now. */
export function wentOnFrom(place: string): Pick<Held, "seen" | "version" | "base" | "sent"> {
  const known = there(place);
  return {
    seen: Number(known?.version ?? 0),
    version: known?.version ?? "0",
    ...(known && { base: { text: known.text, blocks: Array.isArray(known.blocks) && known.blocks.length > 0 ? JSON.stringify(known.blocks) : "" } }),
    ...(sentThere.has(place) && { sent: sentThere.get(place) }),
  };
}

/** Keeps the words in a box here as they are typed, at once — a browser
 * killed the moment after a key has them —, the server's draft following a
 * moment after (useBoxDraft.ts); an emptied box keeps none. */
export function holdTyped(place: string, text: string, blocks: string, files: WaitingFile[]): Promise<boolean> {
  if (!text.trim() && !files.length) return letGo(place);
  return hold(place, { text, blocks, files, at: Date.now(), ...wentOnFrom(place) });
}

/** Keeps the words and files of a message that wasn't sent as its box's again, above what is put there since, till the
 * box has them and keeps them itself; whether they are on the disk. */
export function holdGivenBack(place: string, text: string, blocks = "", sent: SentFile[] = []): Promise<boolean> {
  return write((all) => {
    const since = all[place], had = since?.files ?? [];
    const back = sent.filter((file) => !had.some((one) => one.id === file.id)).map(asWaiting);
    const same = since?.text.trim() === text.trim();
    if (since && same && back.length === 0) return;
    const words = !since?.text.trim() || same ? { text, blocks } : text.trim() ? joined({ text, blocks: parsedBlocks(blocks) }, since.text, since.blocks) : { text: since.text, blocks: since.blocks };
    all[place] = { ...words, files: [...back, ...had], at: Date.now(), ...wentOnFrom(place) };
  });
}

/** A file a message went with, or a message it forwarded, as a draft keeps it. */
export const asWaiting = ({ id, name, size, media, thumb, forward }: SentFile): WaitingFile => ({ id, name, size, ...(media && { media }), ...(thumb && { thumb }), ...(forward && { forward }) });

/** Lets go of the words kept at a place — with `upTo`, only words written by
 * then: the server has them. */
export function letGo(place: string, upTo = Infinity): Promise<boolean> {
  if (upTo === Infinity) sentThere.delete(place);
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
  if (!text.trim()) return { text: draft.text, blocks: Array.isArray(draft.blocks) && draft.blocks.length > 0 ? JSON.stringify(draft.blocks) : "" };
  const elements = joinWords(elementsOf(draft.text, draft.blocks), elementsOf(text, parsedBlocks(blocks)));
  return { text: `${draft.text}\n${text}`, blocks: JSON.stringify([{ type: "rich_text", elements }]) };
}

// Refusals saying the place is gone for good (left, or never one): its words can't go there.
const placeGone = new Set(["channel_not_found", "invalid_destinations"]);
const settled = (answer: { ok: true } | { ok: false; error: string }) => answer.ok || placeGone.has(answer.error);

const destinationsOf = (place: string) => {
  const [channel = "", thread = ""] = place.split("|");
  return JSON.stringify([thread ? { channel_id: channel, thread_ts: thread } : { channel_id: channel }]);
};
export const placeOf = (draft: DraftObject) => `${draft.destinations?.[0]?.channel_id ?? ""}|${draft.destinations?.[0]?.thread_ts ?? ""}`;
const lines = (kept: Kept) => elementsOf(kept.text, parsedBlocks(kept.blocks));

/** The words kept at a place as they are to be put on the server, the draft
 * there being this one now: in its place where nothing was written there
 * since but from here; with what was written there on another device, each
 * once; null where the draft there has all of it. */
export function withThere(held: Held, now: DraftObject): Held | null {
  const seen = Number(now.last_updated_ts), version = now.last_updated_ts;
  const theirs = elementsOf(now.text, now.blocks), own = lines(held);
  const had = [held.base, ...(held.sent ?? []), ...(sentThere.get(placeOf(now)) ?? [])].filter((one): one is Kept => Boolean(one)).map(lines);
  const same = (one: RichElement[]) => canonical(one) === canonical(theirs);
  const there = waitingIn(now);
  const files = [...there, ...(held.files ?? [])].filter((one, at, all) => all.findIndex(({ id }) => id === one.id) === at);
  const sameFiles = files.length === there.length;
  if (sameFiles && same(own)) return null;
  if (version === held.version || seen <= held.seen || had.some(same)) return { ...held, seen, version };
  if (sameFiles && beside(own, theirs, []).words.length === 0) return null;
  const elements = both(theirs, own, had);
  return { ...held, text: toText(elements), blocks: elements.length > 0 ? JSON.stringify([{ type: "rich_text", elements }]) : "", files, seen, version };
}

/** Puts the words kept at a place on the server as the draft there — with
 * what another device wrote there since this one knew it, which the server
 * says rather than let go (draft_changed) —; they are let go here once they
 * are there, or the place is gone. */
export async function sendHeld(place: string, held: Held): Promise<Answered<DraftAnswer>> {
  let words = held;
  for (let turn = 0; ; turn += 1) {
    const sent = { text: words.text, blocks: words.blocks };
    noteSent(place, sent);
    const answer = await callMethod("drafts.create", {
      destinations: destinationsOf(place), ...sent, last_updated_ts: words.version ?? String(words.seen), ...(words.files ? keptArgs(words.files) : {}),
    });
    if (answer.ok || answer.error !== "draft_changed" || turn === 4) {
      // What was sent before it can't be the draft there any more.
      if (answer.ok) sentThere.set(place, (sentThere.get(place) ?? []).slice((sentThere.get(place) ?? []).indexOf(sent)));
      if (settled(answer)) void letGo(place, held.at);
      return answer;
    }
    const read = await callMethod("drafts.list");
    if (!read.ok) return read;
    const now = read.drafts.find((one) => placeOf(one) === place);
    const next = now ? withThere(words, now) : { ...words, seen: 0, version: "0" };
    if (!next) {
      void letGo(place, held.at);
      return { ok: true, draft: now! };
    }
    words = next;
  }
}

/** Puts everything kept here on the server; whether none of it waits now. */
export async function sendAllHeld(): Promise<boolean> {
  const sent = await Promise.all(Object.entries(await heldHere()).map(([place, held]) => sendHeld(place, held)));
  return sent.every(settled);
}
