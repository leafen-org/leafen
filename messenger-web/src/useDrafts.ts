// The reader's drafts, kept on the server for all their devices: one a
// place (a conversation, or a thread in it), saved as they write and let go
// when what they wrote is sent or emptied. Each is kept on this device too
// until the server has it (deviceDrafts.ts), and what the server didn't get
// goes to it as the drafts are read again — unless the draft there changed
// on another device after it was written here: the later one stays.
import { useCallback, useRef, useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { heldHere, hold, joined, knowDrafts, letGo, sendHeld } from "./deviceDrafts";
import type { WaitingFile } from "./useAttachments";

export type Draft = { id: string; channel: string; thread: string; text: string; blocks: unknown; files: WaitingFile[]; updated: number };
type Raw = { id: string; text?: string; blocks?: unknown; files?: WaitingFile[]; last_updated_ts?: string; destinations?: { channel_id: string; thread_ts?: string }[] };

function fromRaw(raw: Raw): Draft {
  const place = raw.destinations?.[0];
  return {
    id: raw.id,
    channel: place?.channel_id ?? "",
    thread: place?.thread_ts ?? "",
    text: raw.text ?? "",
    blocks: raw.blocks,
    files: raw.files ?? [],
    updated: Number(raw.last_updated_ts ?? 0),
  };
}

export function placeKey(channel: string, thread = ""): string {
  return `${channel}|${thread}`;
}

export function useDrafts() {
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
    const read: Record<string, Draft> = Object.fromEntries((answer.drafts as Raw[]).map(fromRaw).map((draft) => [placeKey(draft.channel, draft.thread), draft]));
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
        keep(answer.draft as Raw);
        letGo(place, at);
      }
      return answer.ok;
    },
    [drop, keep],
  );

  const remove = useCallback(
    async (id: string) => {
      const there = Object.values(current.current).find((draft) => draft.id === id);
      if (there) letGo(placeKey(there.channel, there.thread));
      drop(id);
      await act("drafts.delete", { draft_id: id }, () => there && setDrafts((now) => ({ ...now, [placeKey(there.channel, there.thread)]: there })));
    },
    [drop],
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

  return { drafts, known, load, save, remove, onEvent, forget: drop };
}
