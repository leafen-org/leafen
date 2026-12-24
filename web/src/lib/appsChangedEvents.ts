import { useCallback, useEffect, useRef } from "react";
import { isServerUnreachable, retryWhenServerMayAnswer } from "@/lib/serverReach";
import { forgetKeptApps } from "@/lib/startScreenKept";
import type { Session } from "@/types";
import { comingBack } from "../../../shared-web/src/comingBack";
import { hearServer } from "../../../shared-web/src/openOnServer";

// An app was installed, removed or given to people, or what the server offers
// changed, on this screen or in a window over it, or elsewhere — by an
// administrator on another device, say, which the workspace's change socket
// tells of (useWorkspaceChangeFollow.ts): the screens that list apps read
// them again.

const APPS_CHANGED_EVENT = "leafen:apps-changed";

/** The apps changed: the screens that list them read them again, and the start screen's next first picture has none of those before it (lib/startScreenKept.ts). */
export function announceAppsChanged() {
  if (typeof window === "undefined") return;
  forgetKeptApps();
  window.dispatchEvent(new Event(APPS_CHANGED_EVENT));
}

// One reading for all of a while: the person coming back and the socket opening again as they do are one reason to read.
let again: ReturnType<typeof comingBack> | null = null;
const readAgain = () => (again ??= comingBack(() => window.dispatchEvent(new Event(APPS_CHANGED_EVENT))));

/**
 * The apps may have changed while this screen heard nothing: the screens that
 * list them read them again, not more than once in a while however often it is
 * said (comingBack.ts), and what is kept stands meanwhile.
 */
export function announceAppsMayHaveChanged() {
  if (typeof window !== "undefined") readAgain().ask();
}

/**
 * Hears of the apps changing anywhere on the socket every signed-in screen
 * holds (openOnServer.ts), for a screen that holds no workspace's change
 * socket, which tells the pages so — the start screen: as the server says
 * they changed, since the screen came too, or as the socket opens again, for
 * what changed while it wasn't open. The page's first opening, by a server
 * that doesn't say what changed before it, finds the apps the screen read as
 * it came. Answers how to stop.
 */
export function hearAppsOnServer(): () => void {
  return hearServer("apps", (why) => {
    if (why === "came") return;
    if (why === "opened") announceAppsMayHaveChanged();
    else announceAppsChanged();
  });
}

export function onAppsChanged(listener: () => void): () => void {
  if (typeof window === "undefined") return () => {};
  window.addEventListener(APPS_CHANGED_EVENT, listener);
  return () => window.removeEventListener(APPS_CHANGED_EVENT, listener);
}

/** onAppsChanged for a place apps run in: it hears as the person comes back to the page from another window too, where they may have changed them. */
export function onAppsChangedOrComingBack(listener: () => void): () => void {
  if (typeof window !== "undefined") readAgain();
  return onAppsChanged(listener);
}

// The lists about the person's apps last read in this tab, by the person
// and the list: shown at once when "앱" opens again, the server's answer
// replacing them (2026-11-16: offline, "앱 비밀번호", the credentials and
// the schedules were gone until each request gave up, as the app list was
// on 2026-11-15).
const keptLists = new Map<string, unknown>();
// The screens that hold each list now: one list, wherever it is drawn — a change one of them took shows in all.
const holders = new Map<string, Set<(list: unknown) => void>>();

function keptKey(session: Session, name: string) {
  return `${session.user.id}/${name}`;
}

/** The list named last read in this tab for the person, if any. */
export function keptAppsList<T>(session: Session | null | undefined, name: string): T | undefined {
  return session ? keptLists.get(keptKey(session, name)) as T | undefined : undefined;
}

/** Keeps a list read, or as a change left it, and gives it to every screen that holds the list now but `from`, which has it. */
export function keepAppsList<T>(session: Session, name: string, list: T, from?: (list: T) => void) {
  const key = keptKey(session, name);
  keptLists.set(key, list);
  for (const hold of [...holders.get(key) ?? []]) if (hold !== from) hold(list);
}

/** Holds the list named: `hold` has each one kept by another screen — read, or as a change left it — while it is held. */
export function holdAppsList<T>(session: Session, name: string, hold: (list: T) => void): () => void {
  const key = keptKey(session, name);
  const held = holders.get(key) ?? new Set();
  holders.set(key, held);
  held.add(hold as (list: unknown) => void);
  return () => {
    held.delete(hold as (list: unknown) => void);
    if (!held.size) holders.delete(key);
  };
}

/**
 * A list about the person's apps, read when the screen opens and again
 * whenever apps change, the latest reading winning (2026-11-11: an app
 * installed on /apps was missing from its "앱 비밀번호" until the page was
 * opened again). Each list read is kept by its name (keptAppsList), and
 * the returned adopt keeps one a change answered with; either goes to the
 * other screens that hold the same list (holdAppsList), so a change taken
 * shows in each of them though the reading after it fails. A reading that
 * found the server away is read again once the server may answer
 * (retryWhenServerMayAnswer) — the read itself fails at once while the
 * app knows the connection is lost (answeredUnlessAway, personAppsApi.ts).
 * Another `turn` reads it again at once, as "다시 시도" under a list that
 * went unread does.
 */
export function useAppsListReading<T>(session: Session, name: string, read: (session: Session) => Promise<T>, adopt: (list: T) => void,
  failed: (failure: unknown) => void = () => undefined, turn = 0): (list: T) => void {
  const handlers = useRef({ read, adopt, failed });
  const holding = useRef<(list: T) => void>(() => undefined);
  useEffect(() => { handlers.current = { read, adopt, failed }; });
  useEffect(() => {
    let live = true;
    let latest = 0;
    let stopRetry: (() => void) | null = null;
    const hold = (list: T) => { if (live) handlers.current.adopt(list); };
    holding.current = hold;
    const stopHolding = holdAppsList(session, name, hold);
    const reading = () => {
      const mine = ++latest;
      handlers.current.read(session).then((list) => {
        if (mine === latest) keepAppsList(session, name, list, hold);
        stopRetry?.();
        stopRetry = null;
        if (live && mine === latest) handlers.current.adopt(list);
      }, (failure) => {
        if (!live || mine !== latest) return;
        handlers.current.failed(failure);
        if (isServerUnreachable(failure) && !stopRetry) stopRetry = retryWhenServerMayAnswer(reading);
      });
    };
    reading();
    const stop = onAppsChanged(reading);
    return () => { live = false; stop(); stopHolding(); stopRetry?.(); };
  }, [session, name, turn]);
  return useCallback((list: T) => {
    keepAppsList(session, name, list, holding.current);
    handlers.current.adopt(list);
  }, [session, name]);
}
