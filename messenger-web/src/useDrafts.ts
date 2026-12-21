// The reader's drafts, kept on the server for all their devices: one a
// place (a conversation, or a thread in it), saved as they write and let go
// when what they wrote is sent or emptied. Each is kept on this device too
// until the server has it (deviceDrafts.ts), and what the server didn't get
// goes to it as the drafts are read again — unless the draft there changed
// on another device after it was written here: the later one stays.
import { useCallback, useMemo, useRef, useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { asWaiting, heldHere, hold, joined, knowDrafts, letGo, sendHeld } from "./deviceDrafts";
import type { DraftObject } from "./draftsWire.generated";
import type { Left, useLeftSends } from "./leftSends";
import type { Unanswered } from "./unansweredSends";
import type { WaitingFile } from "./useAttachments";

export type Draft = { id: string; channel: string; thread: string; text: string; blocks: unknown; files: WaitingFile[]; updated: number; left?: "waits" | "not" };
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
    // The uploads waiting in its box, as the box keeps them (useAttachments.ts).
    files: (raw.files as WaitingFile[] | undefined) ?? [],
    updated: Number(raw.last_updated_ts ?? 0),
  };
}

export function placeKey(channel: string, thread = ""): string {
  return `${channel}|${thread}`;
}

// Whether a draft's words are a message sent from its place and left there
// (leftSends.ts): it was kept as they were written, and would show them twice.
const covers = (sent: Unanswered, draft: Draft) =>
  draft.files.every((file) => sent.files?.some((one) => one.id === file.id)) && draft.channel === sent.channel && draft.thread === sent.thread && sent.text.startsWith(draft.text.trim());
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
  knowDrafts((place) => current.current[place]?.updated ?? 0);

  const load = useCallback(async () => {
    const answer = await callMethod("drafts.list");
    if (!answer.ok || !Array.isArray(answer.drafts)) {
      window.setTimeout(() => void load(), 3000);
      return;
    }
    const read: Record<string, Draft> = Object.fromEntries(answer.drafts.map(fromRaw).map((draft) => [placeKey(draft.channel, draft.thread), draft]));
    const sending: Promise<void>[] = [];
    for (const [place, held] of Object.entries(await heldHere())) {
      const there = read[place];
      if (there && there.updated > held.seen && there.updated * 1000 > held.at) {
        letGo(place, held.at);
        continue;
      }
      const [channel = "", thread = ""] = place.split("|");
      read[place] = { id: there?.id ?? "", channel, thread, text: held.text, blocks: held.blocks ? JSON.parse(held.blocks) : [], files: held.files ?? [], updated: held.at / 1000 };
      sending.push(sendHeld(place, held).then((sent) => void (sent.ok && keep(sent.draft as Raw))));
    }
    setDrafts(read);
    setKnown(true);
    await Promise.all(sending);
  }, []);

  const keep = useCallback((raw: Raw) => {
    const draft = fromRaw(raw);
    setDrafts((now) => ({ ...now, [placeKey(draft.channel, draft.thread)]: draft }));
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
          await act("drafts.delete", { draft_id: there.id });
        }
        return true;
      }
      const destinations = JSON.stringify([thread ? { channel_id: channel, thread_ts: thread } : { channel_id: channel }]);
      // Kept here first, as they are written there: closed before the server
      // answers, or with no answer at all, the words are still here.
      const at = Date.now();
      hold(place, { ...(join ? joined(there, text, blocks) : { text, blocks }), files: files ?? there?.files, at, seen: there?.updated ?? 0 });
      const answer = await callMethod("drafts.create", { destinations, text, blocks, ...(join ? { join: "true" } : {}), ...(files ? { files: JSON.stringify(files) } : {}) });
      if (answer.ok) {
        keep(answer.draft);
        letGo(place, at);
      }
      return answer.ok;
    },
    [drop, keep],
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
        files: JSON.stringify([...(beside?.files ?? []).filter((file) => !sent.files!.some((one) => one.id === file.id)), ...sent.files.map(asWaiting)]),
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
      await act("drafts.delete", { draft_id: gone }, () => there && setDrafts((now) => ({ ...now, [placeKey(there.channel, there.thread)]: there })));
    },
    [drop, sends],
  );

  /** What the live line says of drafts, from this person's other devices. */
  const onEvent = useCallback(
    (event: { type: string; draft?: unknown; draft_id?: unknown }) => {
      if (event.type === "draft_update" && event.draft) keep(event.draft as Raw);
      else if (event.type === "drafts_changed") void load();
      else if (event.type === "draft_delete" && typeof event.draft_id === "string") drop(event.draft_id);
    },
    [keep, drop, load],
  );

  return { drafts: inBoxes, listed, known, load, save, takeIn, beside, letGoOf, remove, sendAgain: sends.again, onEvent, forget: drop };
}
