// The simplified layout (환경설정 › 접근성 › "단순 레이아웃 모드"), as Slack's:
// on a computer too one thing fills the screen at a time — the workspace's
// own page, a tab's list, what was opened from it, its thread —, each a step
// of the browser's history, as a phone's layer has them (phone.ts). Kept on
// the account, and in this browser to draw it before the account is read. A
// phone's width is the phone's layer alone.
import { useEffect, useSyncExternalStore } from "react";

import { keep, kept, useKept } from "./kept";
import { prefKept, prefNow, setMyPref, useMyPref, useMyPrefsRead } from "./myPrefs";
import { goOut, narrow, oneAtATime, stepOut, useNarrow } from "./phone";

const KEPT = "simple-layout";

/** Whether the screen is laid out so, asked outside a screen (a press, a key). */
export const simpleNow = (): boolean => (prefKept("simple_layout") ? prefNow("simple_layout") : kept(KEPT)) === "true" && !narrow();

/** Whether the screen is laid out so now. */
export function useSimple(): boolean {
  const mine = useMyPref("simple_layout") === "true";
  const read = useMyPrefsRead();
  const before = useKept(KEPT) === "true";
  const phone = useNarrow();
  return (read ? mine : before) && !phone;
}

/** The same for the screen itself, which keeps it and goes a step at a time
 * by it: what its frame is marked with while it is laid out so (simple.css). */
export function useSimpleScreen() {
  const simple = useSimple(), at = useLanding();
  const tools = useMyPref("simple_tools") || "folded";
  const mine = useMyPref("simple_layout") === "true";
  const read = useMyPrefsRead();
  useEffect(() => {
    if (read && mine !== (kept(KEPT) === "true")) keep(KEPT, mine ? "true" : null);
  }, [read, mine]);
  useEffect(() => oneAtATime(simple), [simple]);
  return simple ? { "data-simple": at ? "landing" : "", "data-tools": tools } : undefined;
}

// Whether the workspace's own page is the one that shows, and whether the
// layout introduces itself: the first time it is turned on.
let landing = Boolean((window.history.state as { landing?: boolean } | null)?.landing);
let welcoming = false;
const told = new Set<() => void>();
function set(next: boolean) {
  if (landing === next) return;
  landing = next;
  for (const tell of told) tell();
}

const hear = (tell: () => void) => (told.add(tell), () => void told.delete(tell));

export const useLanding = () => useSyncExternalStore(hear, () => landing);
export const useWelcoming = () => useSyncExternalStore(hear, () => welcoming);

export function welcomed() {
  welcoming = false;
  for (const tell of told) tell();
}

/** Whether a message's tools are folded into its ⋮, as the layout has them until asked otherwise. */
export const useFoldedTools = () => {
  const simple = useSimple(), tools = useMyPref("simple_tools");
  return simple && tools !== "hover";
};

/** To the workspace's own page. */
export function toLanding() {
  if (landing) return;
  stepOut({ landing: true });
  set(true);
}

/** From it, or from what was opened — a thread over it too, which closes —,
 * to the list of the tab that is on. */
export function toList(over = false) {
  if (!landing && !over) return goOut();
  stepOut({});
  set(false);
}

window.addEventListener("popstate", (event) => set(Boolean((event.state as { landing?: boolean } | null)?.landing)));

/** Turns it on — to the workspace's own page — or off, the screen as it was before. */
export function setSimple(on: boolean) {
  if (on && prefNow("simple_layout") === "") welcoming = true;
  void setMyPref("simple_layout", String(on));
  if (on) toLanding();
  else set(false);
}
