import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { Held } from "@/bringInWire.generated";
import type { Session } from "@/types";
import { countOf, mayTurnOn } from "./bringInModel";

/** What a window says of its last press: done, or failed and why. */
export type SaidOfPress = { text: string; failed: boolean };

/** One press at a time, and what came of it: its own words, or `failure` where it failed. */
export function usePress() {
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState<SaidOfPress | null>(null);
  const press = useCallback(async (call: () => Promise<SaidOfPress | null>, failure: string) => {
    setBusy(true);
    setSaid(null);
    try {
      setSaid(await call());
    } catch {
      setSaid({ text: failure, failed: true });
    } finally {
      setBusy(false);
    }
  }, []);
  return { busy, said, press };
}

/** The things of an import that came in off, read as its window opens, chosen and turned on for everyone in one call. */
export function useHeld(session: Session, id: string) {
  const { t } = useTranslation("bringIn");
  const [held, setHeld] = useState<readonly Held[] | null>(null);
  const [unread, setUnread] = useState(false);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const { busy, said, press } = usePress();
  const read = useCallback(() => {
    const controller = new AbortController();
    setUnread(false);
    api.bringInHeld(session, id, { signal: controller.signal }).then((answer) => setHeld(answer.held), () => { if (!controller.signal.aborted) setUnread(true); });
    return () => controller.abort();
  }, [id, session]);
  useEffect(read, [read]);
  const list = held?.filter((thing) => thing.state !== "gone") ?? [];
  const turnOn = (ids: readonly string[]) => press(async () => {
    const answer = await api.openBringInHeld(session, id, ids);
    const now = new Map(answer.held.map((thing) => [thing.id, thing]));
    const next = (held ?? []).map((thing) => now.get(thing.id) ?? thing);
    setHeld(next);
    const asked = new Set(ids), left = next.filter((thing) => asked.has(thing.id) && mayTurnOn(thing));
    setChosen(new Set(left.map((thing) => thing.id)));
    return left.length ? { text: t("held.someLeft", { count: countOf(left) }), failed: true }
      : { text: t("held.turned", { count: countOf(next.filter((thing) => asked.has(thing.id))) }), failed: false };
  }, t("held.failed"));
  return { held, list, unread, read, chosen, setChosen, chosenCount: countOf(list.filter((thing) => chosen.has(thing.id))), busy, said, press, turnOn };
}

export type HeldRead = ReturnType<typeof useHeld>;
