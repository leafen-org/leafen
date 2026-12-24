import { useCallback, useEffect, useState } from "react";
import { PlatformRefused } from "@/components/admin/platformAnswered";
import { answerPlatformGuestAsk, readPlatformGuestAsks, type PlatformGuestAsk } from "@/components/admin/platformAppsApi";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";

/** Why an answer wasn't taken: every app's invite links blocked for the server, the app or its request gone, or anything else. */
type Failed = "blocked" | "gone" | "failed";

/**
 * The requests to let an app take guests by link, use another app or be used
 * by someone, that an administrator's inbox rows are about, as they stand: one waiting, which the row allows or
 * declines, or answered, by whom and when — there or anywhere else, in Server
 * admin › Apps or on the app's page. One no longer there went with its app.
 */
export function useGuestAsks(askIds: string[], session: Session) {
  // As read: null for one no longer there.
  const [asks, setAsks] = useState<Record<string, PlatformGuestAsk | null>>({});
  const [busy, setBusy] = useState("");
  const [failed, setFailed] = useState<Record<string, Failed>>({});
  const [loadFailed, setLoadFailed] = useState(false);
  const [turn, setTurn] = useState(0);
  const key = [...new Set(askIds)].slice(0, 100).join(",");

  useEffect(() => {
    setLoadFailed(false);
    if (!key) return;
    const controller = new AbortController();
    const ids = key.split(",");
    readPlatformGuestAsks(session, ids, controller.signal).then((read) => {
      if (!controller.signal.aborted) setAsks(Object.fromEntries(ids.map((id) => [id, read.find((ask) => ask.id === id) ?? null])));
    }).catch((failure: unknown) => {
      // One who administers the server no more has nothing to answer.
      if (!controller.signal.aborted) setLoadFailed(!(failure instanceof PlatformRefused && failure.code === "not_administrator"));
    });
    return () => controller.abort();
  }, [key, session, turn]);

  /** Allows it, or declines; whether the answer was taken. */
  const answer = useCallback(async (askId: string, allow: boolean) => {
    if (busy) return false;
    setBusy(askId);
    setFailed(({ [askId]: _earlier, ...others }) => others);
    try {
      const { ask } = await answerPlatformGuestAsk(session, askId, allow, asks[askId]?.people?.map((person) => person.userId));
      setAsks((current) => ({ ...current, [askId]: ask }));
      announceAppsChanged();
      return true;
    } catch (failure) {
      const code = failure instanceof PlatformRefused ? failure.code : "";
      setFailed((current) => ({ ...current, [askId]: code === "guests_blocked" ? "blocked" : code === "ask_gone" ? "gone" : "failed" }));
      return false;
    } finally {
      setBusy("");
    }
  }, [asks, busy, session]);

  const retry = useCallback(() => setTurn((current) => current + 1), []);
  return { answer, asks, busy, failed, loadFailed, retry };
}
