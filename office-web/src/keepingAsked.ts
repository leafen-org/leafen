// The files the person asked by name to have on this device ("Available
// offline"), kept by the office's own page: the drive's page keeps them with
// the rest of what belongs here (drive-web/src/offline/offline.ts), but none
// may be open, and a file asked for from an editor then came only once the
// drive was. So it is with what they made or changed here without the server
// and closed: it goes to the drive from whichever page of the two apps is open
// next. An editor's page or a home takes its turn after whichever tab has it,
// and with every file asked for here already, and nothing waiting to go, asks
// the server nothing.
import { useEffect } from "react";
import { changedHere } from "@leafen/shared-web/offlineKept";
import { isAsked, isHere, nowHere, offlineNow, onAsked, onlyReadHere, readOffline } from "@leafen/shared-web/offlineMarks";
import { keepAll, turnToKeep } from "@leafen/shared-web/offlineKeeping";
import { sendWaiting } from "./offline";
import { signedInAs } from "./whose";

/** How long after a page opened it looks whether something asked for isn't here, leaving what it opens the line first. */
const START_MS = 5_000;
/** How long after a turn that left something out, as the server was away or a file came cut short, it is tried again. */
const AGAIN_MS = 60_000;
/** And after one that this browser had no room for. */
const NO_ROOM_MS = 10 * 60_000;

/** Whether a file asked for isn't here yet, or what it is edited with. */
const missing = () => offlineNow().on && (offlineNow().list?.asked ?? []).some((id) => isAsked(id) && (!isHere(id) || onlyReadHere(id)));

function keepAsked(user: string): () => void {
  const gone = new AbortController();
  let timer = 0;
  let waiting = false;
  /** Asked for while files were being kept: the turn goes on with it. */
  let asked = false;
  let room = true;
  const here = () => !gone.signal.aborted && signedInAs(user) && navigator.onLine !== false;
  const live = () => here() && offlineNow().on;
  const waits = async () => (await changedHere(user)).length > 0;
  const plan = (after: number) => {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => void look(), after);
  };
  const look = async () => {
    if (waiting || !here()) return;
    waiting = true;
    try {
      if (!(missing() && live()) && !(await waits())) return;
      await navigator.locks.request(turnToKeep, { signal: gone.signal }, async () => {
        // The tab that had the turn before may have kept it.
        await readOffline(user);
        await sendWaiting(user, here);
        do {
          asked = false;
          if (missing() && live()) room = await keepAll(user, () => live() && !asked, ({ done, of }, list) => nowHere(list, done < of ? { done, of } : null), { recent: false });
        } while (asked && live());
      });
    } catch {
      // The page going, or a full disk.
    } finally {
      waiting = false;
      if (!gone.signal.aborted && (missing() || (await waits().catch(() => false)))) plan(room ? AGAIN_MS : NO_ROOM_MS);
    }
  };
  const again = () => ((asked = true), plan(0));
  const stop = onAsked(again);
  // The server may have been away with the network there: looked at again as the page is.
  const seen = () => !document.hidden && plan(0);
  window.addEventListener("online", again);
  document.addEventListener("visibilitychange", seen);
  void readOffline(user).then(() => plan(START_MS), () => undefined);
  return () => {
    gone.abort();
    window.clearTimeout(timer);
    stop();
    window.removeEventListener("online", again);
    document.removeEventListener("visibilitychange", seen);
  };
}

/** Keeps what the person asked for while this page is open. */
export function KeepsAsked({ user }: { user: string }): null {
  useEffect(() => keepAsked(user), [user]);
  return null;
}
