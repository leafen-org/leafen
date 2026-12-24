// The reader's drafts, kept on the server for all their devices: one a
// place (a conversation, or a thread in it), saved as they write and let go
// when what they wrote is sent or emptied. Each is kept on this device too
// until the server has it (deviceDrafts.ts), and what the server didn't get
// goes to it as the drafts are read again — with what another device wrote
// there meanwhile, as where that is heard of at once: both stay.
import { useCallback, useMemo, useRef, useState } from "react";

import { act, sayWhy } from "./act";
import { callMethod } from "./api";
import { asWaiting, heldHere, hold, joined, knowDrafts, letGo, placeOf, sendHeld, wentOnFrom, withThere } from "./deviceDrafts";
import type { DraftObject } from "./draftsWire.generated";
import type { Left, useLeftSends } from "./leftSends";
import type { Unanswered } from "./unansweredSends";
import { clearBox, joinBox, waitsAgain } from "./useAttachments";
import { wordsAgain } from "./useBoxDraft";
import { keptArgs, waitingIn, type WaitingFile } from "./waitingFiles";

export type Draft = { id: string; channel: string; thread: string; text: string; blocks: unknown; files: WaitingFile[]; updated: number; left?: "waits" | "not";
  // When it last changed, as the server writes it.
  version?: string };
// A draft as the server says it; one the live line tells of is read the same way.
type Raw = DraftObject;

function fromRaw(raw: Raw): Draft {
  const place = raw.destinations?.[0];
  return {
    id: raw.id,
    channel: place?.channel_id ?? "",
    thread: place?.thread_ts ?? "",
    text: raw.text ?? "",
    blocks: raw.blocks,
    // What waits in its box beside the words, as the box keeps it (useAttachments.tsx).
    files: waitingIn(raw),
    updated: Number(raw.last_updated_ts ?? 0),
    version: raw.last_updated_ts,
  };
}

export function placeKey(channel: string, thread = ""): string {
  return `${channel}|${thread}`;
}

// Whether a draft's words are a message sent from its place and left there
// (leftSends.ts): it was kept as they were written, and would show them twice.
const wentWith = (sent: Unanswered, file: WaitingFile) => (file.given ? sent.text.includes(file.id) : sent.files?.some((one) => one.id === file.id));
const covers = (sent: Unanswered, draft: Draft) =>
  draft.files.every((file) => wentWith(sent, file)) && draft.channel === sent.channel && draft.thread === sent.thread && sent.text.startsWith(draft.text.trim());
const blocksOf = (draft: Draft) => (Array.isArray(draft.blocks) && draft.blocks.length > 0 ? JSON.stringify(draft.blocks) : "");
const asDraft = ({ client, sent, waits }: Left): Draft => ({
  id: client, channel: sent.channel, thread: sent.thread, text: sent.text, blocks: sent.blocks ? JSON.parse(sent.blocks) : [],
  files: (sent.files ?? []).map(asWaiting), updated: sent.at / 1000, left: waits ? "waits" : "not",
});

export function useDrafts(sends: ReturnType<typeof useLeftSends>) {
  const { left } = sends;
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  // Whether the reader's drafts have been read: until they are, nothing
  // written is kept as a draft, so none is written over unseen. A read that
  // fails is no "none" — the drafts stay as they were and are read again.
  const [known, setKnown] = useState(false);
  const current = useRef(drafts);
  current.current = drafts;
  // Words kept as they are typed are kept over the drafts as the screens know them.
  knowDrafts((place) => current.current[place]);

  const load = useCallback(async (back = false) => {
    const answer = await callMethod("drafts.list");
    if (!answer.ok || !Array.isArray(answer.drafts)) {
      window.setTimeout(() => void load(back), 3000);
      return;
    }
    if (back) for (const { channel, thread, files } of answer.drafts.map(fromRaw)) {
      const place = placeKey(channel, thread), had = current.current[place]?.files ?? [];
      waitsAgain(files);
      joinBox(place, files.filter((file) => !had.some((one) => one.id === file.id)));
    }
    const read: Record<string, Draft> = Object.fromEntries(answer.drafts.map(fromRaw).map((draft) => [placeKey(draft.channel, draft.thread), draft]));
    const sending: Promise<void>[] = [];
    for (const [place, held] of Object.entries(await heldHere())) {
      const there = answer.drafts.find((draft) => placeOf(draft) === place);
      const words = there ? withThere(held, there) : { ...held, seen: 0, version: "0" };
      if (!words) {
        void letGo(place, held.at);
        continue;
      }
      const [channel = "", thread = ""] = place.split("|");
      read[place] = {
        id: there?.id ?? "", channel, thread, text: words.text, blocks: words.blocks ? JSON.parse(words.blocks) : [], files: words.files ?? [],
        updated: held.at / 1000, version: words.version,
      };
      sending.push(sendHeld(place, words).then((sent) => void (sent.ok && keep(sent.draft))));
    }
    setDrafts(read);
    setKnown(true);
    await Promise.all(sending);
  }, []);

  const keep = useCallback((raw: Raw) => {
    const draft = fromRaw(raw);
    const place = placeKey(draft.channel, draft.thread);
    // Heard of late, what it was before is not what it is.
    setDrafts((now) => (now[place]?.id === draft.id && Number(now[place].version ?? 0) > draft.updated ? now : { ...now, [place]: draft }));
  }, []);

  const drop = useCallback((id: string) => {
    setDrafts((now) => Object.fromEntries(Object.entries(now).filter(([, draft]) => draft.id !== id)));
  }, []);

  /** Saves what is written at a place, with the files waiting in its box
   * (empty, the draft there goes); whether the server kept it. join: words
   * moved here from elsewhere, beside what was left here. */
  const save = useCallback(
    async (channel: string, thread: string, text: string, blocks: string, join = false, files?: WaitingFile[]): Promise<boolean> => {
      const place = placeKey(channel, thread);
      const there = current.current[place];
      if (!text.trim() && (files ?? there?.files ?? []).length === 0) {
        if (join) return true;
        letGo(place);
        if (there) {
          drop(there.id);
          // Written on meanwhile on another device, it stays: read again.
          const answer = await callMethod("drafts.delete", { draft_id: there.id, last_updated_ts: there.version ?? "" });
          if (!answer.ok && answer.error === "draft_changed") void load();
          else if (!answer.ok && answer.error !== "draft_not_found") sayWhy(answer.error);
        }
        return true;
      }
      const destinations = JSON.stringify([thread ? { channel_id: channel, thread_ts: thread } : { channel_id: channel }]);
      // Kept here first, as they are written there: closed before the server
      // answers, or with no answer at all, the words are still here.
      const at = Date.now();
      const both = [...(there?.files ?? []), ...(files ?? []).filter((one) => !there?.files.some((other) => other.id === one.id))];
      if (join && files) waitsAgain(files);
      const held = { ...(join ? joined(there, text, blocks) : { text, blocks }), files: join ? both : (files ?? there?.files), at, ...wentOnFrom(place) };
      void hold(place, held);
      const answer = join
        ? await callMethod("drafts.create", { destinations, text, blocks, join: "true", ...(files ? keptArgs(files) : {}) })
        : await sendHeld(place, held);
      if (answer.ok) {
        keep(answer.draft);
        if (join) (wordsAgain(place), joinBox(place, files ?? []), void letGo(place, at));
      }
      return answer.ok;
    },
    [drop, keep, load],
  );

  // The drafts in their boxes, and with them what was sent and isn't there yet, shown to be so wherever a draft is.
  const inBoxes = useMemo(
    () => (left.length === 0 ? drafts : Object.fromEntries(Object.entries(drafts).filter(([, draft]) => !left.some(({ sent }) => covers(sent, draft))))),
    [drafts, left],
  );
  const listed = useMemo(() => {
    if (left.length === 0) return inBoxes;
    const all = { ...inBoxes };
    for (const one of left) {
      const place = placeKey(one.sent.channel, one.sent.thread);
      all[all[place] ? `${place}#${one.client}` : place] = asDraft(one);
    }
    return all;
  }, [inBoxes, left]);

  /** Puts the words of a message left here back as the draft at its place, after what is written there; whether the server has them. */
  const takeIn = useCallback(
    async (sent: Unanswered): Promise<boolean> => {
      const there = current.current[placeKey(sent.channel, sent.thread)];
      const destinations = JSON.stringify([sent.thread ? { channel_id: sent.channel, thread_ts: sent.thread } : { channel_id: sent.channel }]);
      const beside = there && !covers(sent, there) ? there : undefined;
      // With files, what is left there and they are kept whole: the server joins words alone.
      const whole = sent.files && {
        ...(sent.text.trim() ? joined(beside, sent.text, sent.blocks ?? "") : { text: beside?.text ?? "", blocks: beside ? blocksOf(beside) : "" }),
        ...keptArgs([...(beside?.files ?? []).filter((file) => !sent.files!.some((one) => one.id === file.id)), ...sent.files.map(asWaiting)]),
      };
      const answer = await callMethod("drafts.create", { destinations, ...(whole ?? { text: sent.text, blocks: sent.blocks ?? "", ...(there && !beside ? {} : { join: "true" }) }) });
      if (answer.ok) keep(answer.draft);
      return answer.ok;
    },
    [keep],
  );

  /** A message's words are its place's draft no more: it is sent, or deleted. */
  const letGoOf = useCallback((sent: Unanswered) => {
    letGo(placeKey(sent.channel, sent.thread), sent.at);
    setDrafts((now) => Object.fromEntries(Object.entries(now).filter(([, draft]) => !covers(sent, draft))));
  }, []);

  /** Keeps the words written since at the place of a message left here, whose sending takes the draft there away. */
  const beside = useCallback(
    (sent: Unanswered) => {
      const place = placeKey(sent.channel, sent.thread);
      const there = current.current[place];
      return () => {
        letGoOf(sent);
        const now = current.current[place] ?? there;
        if (there && now && now.id === there.id && !covers(sent, now)) void save(sent.channel, sent.thread, now.text, blocksOf(now), false, now.files);
      };
    },
    [save, letGoOf],
  );

  const remove = useCallback(
    async (id: string) => {
      // One sent and left here: deleted, the draft holding its words goes with it.
      const one = sends.left.find(({ client }) => client === id);
      if (one) void sends.drop(id);
      const there = Object.values(current.current).find((draft) => (one ? covers(one.sent, draft) : draft.id === id));
      if (there) letGo(placeKey(there.channel, there.thread));
      if (one && !there?.id) return;
      const gone = there?.id || id;
      drop(gone);
      // Its files are out of its box too, wherever that opens next.
      if (there) clearBox(placeKey(there.channel, there.thread));
      await act("drafts.delete", { draft_id: gone }, () => there && setDrafts((now) => ({ ...now, [placeKey(there.channel, there.thread)]: there })));
    },
    [drop, sends],
  );

  /** What the live line says of drafts, from this person's other devices. */
  const onEvent = useCallback(
    (event: { type: string; draft?: unknown; draft_id?: unknown; file_id?: unknown }) => {
      if (event.type === "draft_update" && event.draft) keep(event.draft as Raw);
      // A scheduled message that couldn't go is a draft again, its files with it.
      else if (event.type === "drafts_changed") void load(true);
      // One with a file deleted since is read anew without it.
      else if (event.type === "file_deleted" && Object.values(current.current).some((draft) => draft.files.some((file) => file.id === event.file_id))) void load();
      else if (event.type === "draft_delete" && typeof event.draft_id === "string") drop(event.draft_id);
    },
    [keep, drop, load],
  );

  return { drafts: inBoxes, listed, known, load, save, takeIn, beside, letGoOf, remove, sendAgain: sends.again, onEvent, forget: drop };
}
