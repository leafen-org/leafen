import type { TextSpan } from "@/lib/types";
import { isPersonValue, personValue, personValues, storePersonValue, parseStored } from "@/lib/browserStorage";
import { sanitizeTextSpans } from "@/lib/textOperations";
import { typedDraftsKept } from "@/lib/typedDraftSender";
import type { TypedDraft } from "@/lib/typedDrafts";
import { createCommentDraftStore, type CommentDraftStore } from "./commentDraftStore";
import { createCommentFilesStore, keptFilesOf, type CommentFilesStore } from "./commentFilesStore";
import { commentDraftEmpty } from "./commentModel";
import type { CommentQuotePlaces } from "./commentQuotePlaces";

/**
 * Words left in a page's comment field or a thread's reply box outlive the
 * field: the page left, reloaded or opened in another tab, they are there
 * again when the field comes back — a page's under "댓글 추가", a reply's in
 * its box, open — until they are sent or taken out. Before, the words went with the field, without a word, and a
 * phone's Enter, which starts a new line there, left a person thinking
 * words sent that were lost with the page.
 *
 * So do a new comment's on a line or on words of it, with what it was started on
 * and the files it holds, whatever closed its field: a press beside a card, the
 * page left, a window made narrow (KeptNewComment.tsx has them come back). And
 * one on a value of a database's row, or on words of it, whose own places have
 * it come back (useValueCommentKept.ts).
 *
 * The words are the person's, on this browser (browserStorage person
 * values), one value per field, and a field's store is the one every field
 * for it shares while the app is open.
 *
 * A browser writes those values to the disk seconds after they are given, so
 * one killed right after a key had not the last words, nor ever a word's
 * syllable an input method was still making. Until they are written the words
 * are also kept where what a field types is (typedDrafts.ts), at each key and
 * each such letter, and what a tab killed so left is put back in its field's
 * words as Leafen opens again (takeCommentDraftLeft).
 */

/** What a new comment was started on: a block, and the words of it (and of those they run on into) it quotes. */
export type NewCommentPlace = {
  blockId: string;
  initialQuote?: string;
  initialQuoteStart?: number;
  initialQuoteEnd?: number;
  initialQuotePlaces?: CommentQuotePlaces;
};

/** What a new comment was started on in a database: a row's value, whole, or its words from `start` to `end`, the row on `containerPageId`. */
export type NewValueCommentPlace = {
  containerPageId: string;
  rowId: string;
  property: { id: string; name: string };
  quote: string;
  start?: number;
  end?: number;
};

/** A value, and which of its words: two comments on the same are one draft. */
type ValuePlace = Pick<NewValueCommentPlace, "rowId" | "start" | "end"> & { property: { id: string } };

/** What a kept draft is the words of: a page's (or a database page's) new comment, one on a block `on` it, one on a row's value, a thread's reply, or an edit of a comment. */
export type KeptDraftPlace = { page: string } | { block: string; on: string } | { value: ValuePlace } | { reply: string } | { edit: string };

/** A kept draft with its files, and for one on a block or a value what it was started on. */
export type KeptCommentDraftStore = CommentDraftStore & { files: CommentFilesStore; place?: NewCommentPlace; value?: NewValueCommentPlace };

const NAME = "leafen:comment-draft";
/** Each with what takes in the draft as another tab wrote it. */
const stores = new Map<string, KeptCommentDraftStore & { heard(draft: StoredDraft): void }>();
const blockListeners = new Set<() => void>(), valueListeners = new Set<() => void>();
/** How long after the last key the browser has surely written this browser's values down. */
const WRITTEN_DOWN_MS = 15_000;
const KEPT = "comment:";

const onBlocks = (on: string) => `block:${encodeURIComponent(on)}:`;
const VALUES = "value:";

function placePart(place: KeptDraftPlace) {
  if ("block" in place) return `${onBlocks(place.on)}${encodeURIComponent(place.block)}`;
  if ("value" in place) {
    const { rowId, property, start, end } = place.value;
    return [`${VALUES}${encodeURIComponent(rowId)}`, encodeURIComponent(property.id), ...(start === undefined ? [] : [`${start}-${end}`])].join(":");
  }
  if ("edit" in place) return `edit:${encodeURIComponent(place.edit)}`;
  return "page" in place ? `page:${encodeURIComponent(place.page)}` : `reply:${encodeURIComponent(place.reply)}`;
}

type StoredDraft = { spans: TextSpan[]; at: number; place?: NewCommentPlace; value?: NewValueCommentPlace; files: ReturnType<typeof keptFilesOf> };

function read(text: string | null): StoredDraft {
  const value = parseStored(text) as { spans?: unknown; at?: unknown; place?: NewCommentPlace; value?: NewValueCommentPlace; files?: unknown } | null;
  return { spans: sanitizeTextSpans(value?.spans) ?? [], at: typeof value?.at === "number" ? value.at : 0,
    place: typeof value?.place?.blockId === "string" ? value.place : undefined,
    value: typeof value?.value?.rowId === "string" && typeof value.value.property?.id === "string" ? value.value : undefined, files: keptFilesOf(value?.files) };
}

const stored = (userId: string, part: string) => read(personValue(NAME, { userId, part }));

/** The words of a field kept where typing is until the browser has written them down (typedDrafts.ts). */
function typingKept(part: string) {
  const recordKey = `${KEPT}${part}`;
  let turn = 0, timer = 0;
  const settle = () => {
    window.clearTimeout(timer);
    window.removeEventListener("pagehide", settle);
    if (turn) void typedDraftsKept()?.settle(recordKey, turn).catch(() => undefined);
    turn = 0;
  };
  return {
    keep(spans: TextSpan[], at: number, making: boolean) {
      window.clearTimeout(timer);
      turn = typedDraftsKept()?.keep({ recordKey, kind: "comment", mutationId: recordKey, hostPageId: "", value: { title: "", spans }, base: { at } }) ?? 0;
      // A page left as pages are has its values written down.
      window.addEventListener("pagehide", settle);
      if (!making) timer = window.setTimeout(settle, WRITTEN_DOWN_MS);
    },
    settle,
  };
}

function keptStore(userId: string, part: string): KeptCommentDraftStore {
  const key = `${userId}\u0000${part}`;
  const held = stores.get(key);
  if (held) return held;
  const was = stored(userId, part), files = createCommentFilesStore(was.files), typing = typingKept(part);
  let hearing = false;
  const kept = Object.assign(createCommentDraftStore(was.spans), { files, place: was.place, value: was.value,
    heard(draft: StoredDraft) {
      hearing = true;
      Object.assign(kept, { place: draft.place ?? kept.place, value: draft.value ?? kept.value });
      files.heard(draft.files);
      if (!sameWords(draft.spans, kept.get())) kept.set(draft.spans);
      hearing = false;
    } });
  kept.made = (spans) => { if (sameWords(spans, kept.get())) typing.settle(); else typing.keep(spans, Date.now(), true); };
  stores.set(key, kept);
  const write = (typed: boolean) => {
    if (hearing) return;
    const spans = kept.get(), at = Date.now(), up = keptFilesOf(files.get()), empty = commentDraftEmpty(spans);
    const draft: Partial<StoredDraft> = { spans, at, place: kept.place, value: kept.value, files: up.length ? up : undefined };
    storePersonValue(NAME, empty && !up.length ? null : JSON.stringify(draft), { userId, part });
    if (empty) typing.settle();
    else if (typed) typing.keep(spans, at, false);
    const listeners = part.startsWith("block:") ? blockListeners : part.startsWith(VALUES) ? valueListeners : null;
    for (const listener of [...listeners ?? []]) listener();
  };
  kept.subscribe(() => write(true));
  files.subscribe(() => write(false));
  return kept;
}

// Another tab of this browser writes on a draft held here, sends it or lets it go: it is here as it is there, no more to
// be sent from here; and a page's marks count it.
if (typeof window !== "undefined") window.addEventListener("storage", ({ key, newValue }) => {
  if (!key?.includes(NAME)) return;
  for (const [held, store] of stores) {
    const [userId, part] = held.split("\u0000");
    if (isPersonValue(key, NAME, { userId, part })) store.heard(read(newValue));
  }
  for (const listener of [...blockListeners, ...valueListeners]) listener();
});

const sameWords = (left: readonly TextSpan[], right: readonly TextSpan[]) => JSON.stringify(left) === JSON.stringify(right);

/** The draft store of a field that keeps its words (KeptDraftPlace), the same one each time it is asked for. */
export function keptCommentDraftStore(userId: string, place: KeptDraftPlace): KeptCommentDraftStore {
  return keptStore(userId, placePart(place));
}

const holds = (draft: Pick<StoredDraft, "spans">, files: readonly unknown[]) => !commentDraftEmpty(draft.spans) || files.length > 0;

/** Whether a draft has words or files in it. */
export const draftHolds = (draft: KeptCommentDraftStore) => holds({ spans: draft.get() }, draft.files.get());

/** The drafts kept under a name, the last written first: one in use is as it is typed, its files going up among it; the others as this browser keeps them. */
function keptUnder(userId: string, name: string) {
  const kept: { part: string; at: number; place?: NewCommentPlace; value?: NewValueCommentPlace }[] = [], seen = new Set<string>();
  for (const [key, store] of stores) {
    const [owner, part = ""] = key.split("\u0000");
    if (owner !== userId || !part.startsWith(name)) continue;
    seen.add(part);
    if (draftHolds(store)) kept.push({ part, at: stored(userId, part).at || Date.now(), place: store.place, value: store.value });
  }
  for (const [part, text] of Object.entries(personValues(NAME, userId))) {
    if (!part.startsWith(name) || seen.has(part)) continue;
    const draft = read(text);
    if (holds(draft, draft.files)) kept.push({ part, at: draft.at, place: draft.place, value: draft.value });
  }
  return kept.sort((one, other) => other.at - one.at);
}

/** The new comments left on a page's blocks, the last written first: what each was started on. */
export function newCommentsKept(userId: string, on: string): NewCommentPlace[] {
  const parts = onBlocks(on);
  return keptUnder(userId, parts).map(({ part, place }) => place ?? { blockId: decodeURIComponent(part.slice(parts.length)) });
}

/** The new comments left on databases' values, the last written first. */
export const newValueCommentsKept = (userId: string): NewValueCommentPlace[] => keptUnder(userId, VALUES).flatMap(({ value }) => value ? [value] : []);

/** Calls `listener` as a new comment on any block comes to be kept or goes. */
export function onNewCommentsKept(listener: () => void) {
  blockListeners.add(listener);
  return () => { blockListeners.delete(listener); };
}

/** Calls `listener` as a new comment on any value comes to be kept, is written on or goes. */
export function onNewValueCommentsKept(listener: () => void) {
  valueListeners.add(listener);
  return () => { valueListeners.delete(listener); };
}

/** Lets go of a new comment kept on a block, its words and files. */
export function dropNewCommentKept(userId: string, on: string, blockId: string) {
  drop(keptCommentDraftStore(userId, { block: blockId, on }));
}

/** Lets go of one kept on a value. */
export function dropNewValueCommentKept(userId: string, value: NewValueCommentPlace) {
  drop(keptCommentDraftStore(userId, { value }));
}

function drop(kept: KeptCommentDraftStore) {
  kept.files.clear();
  kept.set([]);
}

/** Puts back the words a tab killed left (recoverTypedDrafts), unless this browser keeps newer ones for the field: typed in another tab, or in this one since. */
export function takeCommentDraftLeft(userId: string, { recordKey, value, base }: TypedDraft) {
  const part = recordKey.slice(KEPT.length), spans = sanitizeTextSpans(value?.spans) ?? [], at = (base as { at?: number } | undefined)?.at ?? 0;
  const store = keptStore(userId, part);
  if (stored(userId, part).at > at || sameWords(store.get(), spans)) return;
  store.set(spans);
}
