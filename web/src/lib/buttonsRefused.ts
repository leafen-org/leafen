import { useEffect, useRef, useSyncExternalStore } from "react";
import { api } from "@/api";
import { i18next } from "@/i18n";
import type { InteractiveAutomationButtonRefused } from "@/interactiveAutomationWire.generated";
import type { Session } from "@/types";

/**
 * The buttons of a page whoever reads it can't run, with what they lack for
 * each (GET /pages/{pageId}/buttons/refused): the page and its tables show
 * those faded, saying why under the pointer and at a press. One read serves
 * every button of the page shown; it is asked again as the window comes back,
 * as a button's steps or the page's own access change, and as a press is
 * refused, a database's sharing changing with no word of it here. Until it
 * answers, and where it fails, a button is one that runs: its press asks the
 * server, which says the same.
 */
export type ButtonRefused = InteractiveAutomationButtonRefused;

/** The page a button runs on, for whom: none where what is shown is no page to act on (a version, a preview, a slide). `rowId`: a database page's own, shown alone. */
export interface ButtonPlace {
  session: Session;
  pageId: string;
  rowId?: string;
}

const NONE: ReadonlyMap<string, ButtonRefused> = new Map();
const STEPS_SAVED_WAIT_MS = 1_000;

interface PageRead {
  place: ButtonPlace;
  refused: ReadonlyMap<string, ButtonRefused>;
  listeners: Set<() => void>;
  reading: boolean;
  again: boolean;
}

const reads = new Map<string, PageRead>();
const keyOf = ({ session, pageId, rowId }: ButtonPlace) => `${session.user.id}/${pageId}/${rowId ?? ""}`;

/** Reads the page's refused buttons again, for those of them shown. */
export function askButtonsRefused(place: ButtonPlace) {
  const read = reads.get(keyOf(place));
  if (!read) return;
  read.place = place;
  if (read.reading) { read.again = true; return; }
  read.reading = true;
  void refusedNow(place).then((refused) => {
    const same = refused.size === read.refused.size && [...refused].every(([id, { reason, database }]) => {
      const known = read.refused.get(id);
      return known?.reason === reason && known.database === database;
    });
    if (same) return;
    read.refused = refused;
    for (const listener of read.listeners) listener();
  }).catch(() => undefined).finally(() => {
    read.reading = false;
    if (read.again) { read.again = false; askButtonsRefused(read.place); }
  });
}

async function refusedNow({ session, pageId, rowId }: ButtonPlace): Promise<ReadonlyMap<string, ButtonRefused>> {
  const { buttons } = await api.readPageButtonsRefused(session, pageId, rowId);
  return buttons.length ? new Map(buttons.map((button) => [button.id, button])) : NONE;
}

/** Why the server refused a press, for its notice; the buttons shown read theirs again with it. */
export async function buttonRefusedAtPress(place: ButtonPlace | null, buttonId: string): Promise<string> {
  if (place) askButtonsRefused(place);
  const refused = place && await refusedNow(place).catch(() => NONE);
  return buttonRefusedWords(refused?.get(buttonId) ?? { reason: "page" });
}

function askAllShown() {
  if (document.visibilityState === "visible") for (const read of reads.values()) askButtonsRefused(read.place);
}

function watch(place: ButtonPlace, listener: () => void) {
  const key = keyOf(place);
  if (!reads.size) document.addEventListener("visibilitychange", askAllShown);
  let read = reads.get(key);
  if (!read) reads.set(key, read = { place, refused: NONE, listeners: new Set(), reading: false, again: false });
  read.listeners.add(listener);
  if (read.listeners.size === 1) askButtonsRefused(place);
  return () => {
    read.listeners.delete(listener);
    if (read.listeners.size) return;
    if (reads.get(key) === read) reads.delete(key);
    if (!reads.size) document.removeEventListener("visibilitychange", askAllShown);
  };
}

/** What whoever reads the page lacks for one of its buttons; `steps` changing asks again, once they are saved. */
export function useButtonRefused(place: ButtonPlace | null, buttonId: string, steps = ""): ButtonRefused | undefined {
  const key = place ? keyOf(place) : "";
  const latest = useRef(place);
  latest.current = place;
  const subscribe = useRef<{ key: string; to: (listener: () => void) => () => void }>(undefined);
  if (subscribe.current?.key !== key) {
    subscribe.current = { key, to: (listener) => latest.current ? watch(latest.current, listener) : () => undefined };
  }
  const refused = useSyncExternalStore(subscribe.current.to, () => reads.get(key)?.refused.get(buttonId));
  const asked = useRef(steps);
  useEffect(() => {
    if (asked.current === steps) return undefined;
    asked.current = steps;
    const timer = window.setTimeout(() => { if (latest.current) askButtonsRefused(latest.current); }, STEPS_SAVED_WAIT_MS);
    return () => window.clearTimeout(timer);
  }, [steps]);
  return refused;
}

/** Why a button can't be run, and what to ask for, in a line: its tip, and its notice at a press. */
export function buttonRefusedWords(refused: Pick<ButtonRefused, "reason" | "database">): string {
  switch (refused.reason) {
    case "database": return refused.database
      ? i18next.t("blockItem:button.notAllowedDatabase", { name: refused.database }) : i18next.t("blockItem:button.notAllowedUntitled");
    case "missing": return i18next.t("blockItem:button.notAllowedMissing");
    case "trash": return i18next.t("blockItem:button.notAllowedTrash");
    case "app": return i18next.t("blockItem:button.notAllowedApp");
    case "action": return i18next.t("blockItem:button.notAllowedAction");
    default: return i18next.t("blockItem:button.notAllowedPage");
  }
}
