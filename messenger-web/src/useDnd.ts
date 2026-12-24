// Do Not Disturb as the screens read it (the Web API's dnd.*): the reader's own
// — whether notifications are paused now and until when — and another person's,
// kept as their windows and the workspace hear it change. Their working hours
// are in the time zone kept for them (myPrefs.ts).
import { useCallback, useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import type { DndStatus as DndStatusRecord, DndUpdatedEvent } from "./dndWire.generated";
import { useLive } from "./liveBus";
import { unheard } from "./unheard";

/** A person's Do Not Disturb, as dnd.info and dnd.teamInfo answer it, or nothing known yet ({}). */
export type DndStatus = Partial<DndStatusRecord>;

/** Whether a status pauses notifications now, and until when (unix seconds; 0 unknown). */
export function pausedNow(status: DndStatus | undefined, now = Date.now() / 1000): { paused: boolean; until: number } {
  if (!status) return { paused: false, until: 0 };
  const snooze = status.snooze_enabled && (status.snooze_endtime ?? 0) > now ? (status.snooze_endtime ?? 0) : 0;
  const start = status.next_dnd_start_ts ?? 0;
  const end = status.next_dnd_end_ts ?? 0;
  // Paused by the schedule: it said so and its end hasn't come, or its next pause started.
  const scheduled = status.dnd_enabled ? (status.in_scheduled_pause ? end > now || end === 0 : start > 0 && start <= now && end > now) : false;
  return { paused: Boolean(snooze) || scheduled, until: Math.max(snooze, scheduled ? end : 0) };
}

// Whether the reader's own are paused, as last drawn, for what asks outside a screen (a "/" line's words).
let drawn = false;
export const pausedHere = () => drawn;

export function useMyDnd(me: string) {
  const [status, setStatus] = useState<DndStatus>({});
  const [, tick] = useState(0);
  const again = useRef(0);
  const load = useCallback(async () => {
    window.clearTimeout(again.current);
    const answer = await callMethod("dnd.info");
    if (answer.ok) setStatus(answer);
    // Someone in no workspace has none: read as they come into one.
    else if (answer.error !== "team_not_found") again.current = window.setTimeout(() => void load(), 3000);
  }, []);
  useEffect(() => {
    void load();
    // A pause starts and ends by the clock too.
    const timer = window.setInterval(() => tick((n) => n + 1), 30_000);
    return () => (window.clearInterval(timer), window.clearTimeout(again.current));
  }, [load]);
  useLive((event) => {
    if (unheard(event, /^dnd_updated$/)) void load();
    if (event.type === "dnd_updated" && event.user === me) setStatus((event as unknown as DndUpdatedEvent).dnd_status ?? {});
    // This device's time zone became theirs, maybe before the live line was up to say so.
    else if (event.type === "own_zone_kept") void load();
  });
  const now = pausedNow(status);
  drawn = now.paused;
  return { status, load, ...now };
}

/** Another person's Do Not Disturb (or nobody's: ""). */
export function usePersonDnd(user: string) {
  const [status, setStatus] = useState<DndStatus | undefined>();
  useEffect(() => {
    setStatus(undefined);
    if (!user) return;
    void callMethod("dnd.teamInfo", { users: user }).then((answer) => {
      // quiet: their do-not-disturb is shown once known.
      if (answer.ok) setStatus(answer.users[user]);
    });
  }, [user]);
  useLive((event) => {
    if (event.type === "dnd_updated_user" && event.user === user) setStatus((event as unknown as DndUpdatedEvent).dnd_status);
  });
  return pausedNow(status);
}
