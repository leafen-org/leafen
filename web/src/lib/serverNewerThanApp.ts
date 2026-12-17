import { useEffect, useSyncExternalStore } from "react";
import { api } from "@/api";
import type { Session } from "@/types";
import { isComputerApp } from "./packagedOrigins";
import { onServerAnswersAgain } from "./serverAnswers";

/**
 * A server newer than this app: the Mac and Windows app draws the pages with
 * the screens it carries (the packaged client), and a server that runs a
 * newer Leafen may make addresses and answers those screens don't know yet.
 * The window reads the server's release as it signs in and again each time
 * the server answers after being away (an update restarts it); the app
 * (desktop/update_server_newer.go) says whether it comes after its own. While
 * it does, the band (AppUpdateNotice) and a screen that can't open an address
 * (ServerNewerHint) offer the update: the app fetches the newest version its
 * update list names and then offers the restart, or a store's app opens its
 * store. A company's deployment that turned updating off decides when its
 * apps update, so nothing is offered there. The app's own server runs the
 * app's release, and a server older than this one has no such answer: both
 * say nothing, as does a browser, which loads its server's own screens, and a
 * phone's app, which its store updates.
 */
export type ServerNewer = {
  /** The server's release, newer than the app's. */
  release: string;
  /** A store's app, which its store updates. */
  store: boolean;
  /** The app is fetching the newer version now. */
  updating: boolean;
  /** A press found no newer version for this app yet (its update list lags the server). */
  noneYet: boolean;
  /** The band was closed: it stays closed while the window is open, on every screen that draws it. */
  closed: boolean;
};

let offered: ServerNewer | null = null;
const listeners = new Set<() => void>();

function keep(next: ServerNewer | null) {
  offered = next;
  for (const listener of [...listeners]) listener();
}

async function callUpdater<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await import("@wailsio/runtime");
  return await Call.ByName(`main.Updater.${method}`, ...args) as T;
}

async function readServerNewer(session: Session) {
  try {
    const { release } = await api.readServerRelease(session);
    const [newer, state] = await Promise.all([
      callUpdater<boolean>("NewerThanApp", release),
      callUpdater<{ enabled: boolean; managed: boolean; store?: boolean }>("Enabled"),
    ]);
    const store = state.store === true;
    if (!newer || (state.managed && !store)) {
      keep(null);
      return;
    }
    if (offered?.release === release && offered.store === store) return;
    keep({ release, store, updating: false, noneYet: false, closed: false });
  } catch {
    // An older server has no such answer; one away is asked again once it answers.
  }
}

// One reading at a time for the whole window, however many places show it.
let followers = 0;
let followed: Session | null = null;
let stopFollowing: (() => void) | null = null;

function follow(session: Session): () => void {
  followed = session;
  followers += 1;
  if (followers === 1) {
    void readServerNewer(session);
    stopFollowing = onServerAnswersAgain(() => {
      if (followed) void readServerNewer(followed);
    });
  }
  return () => {
    followers -= 1;
    if (followers > 0) return;
    stopFollowing?.();
    stopFollowing = null;
  };
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/**
 * The newer server's release and what its update stands at, or null. With a
 * session, this place reads it too (the band's places, which have one); a
 * screen without one shows what the band's reading found.
 */
export function useServerNewerThanApp(session?: Session | null): ServerNewer | null {
  const token = session?.token ?? "";
  useEffect(() => {
    if (!session || !isComputerApp()) return undefined;
    return follow(session);
    // The reading follows the sign-in, not each render's copy of the session.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token]);
  return useSyncExternalStore(subscribe, () => offered, () => null);
}

/** Closes the band for the window's life; a screen that can't open an address still offers the update. */
export function closeServerNewerBand(): void {
  if (offered && !offered.closed) keep({ ...offered, closed: true });
}

/**
 * The update a press asks for: the app fetches the newer version now (then
 * its band offers the restart), switches to one already fetched, or opens a
 * store's page. A press that finds nothing newer for this app says so.
 */
export async function updateAppForServer(): Promise<void> {
  const asked = offered;
  if (!asked || asked.updating) return;
  keep({ ...asked, updating: true, noneYet: false });
  let found = true;
  try {
    await callUpdater<void>("UpdateNow");
    if (!asked.store) {
      const [staged, unswitchable] = await Promise.all([
        callUpdater<{ version?: string } | null>("Staged"),
        callUpdater<{ version?: string } | null>("Unswitchable"),
      ]);
      found = Boolean(staged?.version || unswitchable?.version);
    }
  } catch {
    // A download that failed leaves the button to press again.
  } finally {
    if (offered?.release === asked.release) keep({ ...offered, updating: false, noneYet: !found });
  }
}
