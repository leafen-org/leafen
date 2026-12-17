// Do Not Disturb as the screens read it (Slack's dnd.*): the reader's own —
// whether notifications are paused now and until when — and another
// person's, kept as their windows and the workspace hear it change. The
// reader's time zone is kept for their working hours the first time.
import { useCallback, useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";

export type DndStatus = {
  dnd_enabled?: boolean;
  next_dnd_start_ts?: number;
  next_dnd_end_ts?: number;
  is_paused?: boolean;
  in_scheduled_pause?: boolean;
  snooze_enabled?: boolean;
  snooze_endtime?: number;
};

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

export function useMyDnd(me: string) {
  const [status, setStatus] = useState<DndStatus>({});
  const [, tick] = useState(0);
  const load = useCallback(async () => {
    const answer = await callMethod("dnd.info");
    if (answer.ok) setStatus(answer as DndStatus);
    else window.setTimeout(() => void load(), 3000);
  }, []);
  useEffect(() => {
    void load();
    // The first time, the browser's time zone becomes the reader's.
    void callMethod("users.prefs.get").then((answer) => {
      const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
      if (answer.ok && !(answer.prefs as Record<string, unknown>).tz && zone) void callMethod("users.prefs.set", { name: "tz", value: zone }).then(load);
    });
    // A pause starts and ends by the clock too.
    const timer = window.setInterval(() => tick((n) => n + 1), 30_000);
    return () => window.clearInterval(timer);
  }, [load]);
  useLive((event) => {
    if (event.type === "dnd_updated" && event.user === me) setStatus((event.dnd_status as DndStatus) ?? {});
  });
  return { status, load, ...pausedNow(status) };
}

/** Another person's Do Not Disturb (or nobody's: ""). */
export function usePersonDnd(user: string) {
  const [status, setStatus] = useState<DndStatus | undefined>();
  useEffect(() => {
    setStatus(undefined);
    if (!user) return;
    void callMethod("dnd.teamInfo", { users: user }).then((answer) => {
      if (answer.ok) setStatus((answer.users as Record<string, DndStatus>)[user]);
    });
  }, [user]);
  useLive((event) => {
    if (event.type === "dnd_updated_user" && event.user === user) setStatus(event.dnd_status as DndStatus);
  });
  return pausedNow(status);
}
