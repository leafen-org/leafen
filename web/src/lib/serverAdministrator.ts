import { useEffect, useState } from "react";
import { api } from "@/api";
import type { Session } from "@/types";

// Whether the signed-in account administers this server, read once per
// sign-in and shared: only an administrator can turn on what other notes
// point at (an outside address, the server's move), so whoever else reads
// them hears what is so, not what to do about it. A read that failed is no
// answer to keep: it reads as not an administrator where it was asked, and
// the next ask reads again (2026-12-12: one failed read held for the whole sign-in).
const administratorOf = new Map<string, Promise<boolean>>();

/** Whether the signed-in account administers this server, read once per sign-in. */
export function readServerAdministrator(session: Session): Promise<boolean> {
  let reading = administratorOf.get(session.token);
  if (!reading) {
    const asked: Promise<boolean> = api.readAccountState(session).then((state) => state.administrator === true, () => {
      if (administratorOf.get(session.token) === asked) administratorOf.delete(session.token);
      return false;
    });
    reading = asked;
    administratorOf.set(session.token, reading);
  }
  return reading;
}

export function useServerAdministrator(session: Session | null | undefined, ask = true) {
  return useServerAdministratorKnown(session, ask) === true;
}

/** useServerAdministrator for what waits until it is known: null until then. */
export function useServerAdministratorKnown(session: Session | null | undefined, ask = true): boolean | null {
  const [administrator, setAdministrator] = useState<boolean | null>(null);
  useEffect(() => {
    if (!session || !ask) return undefined;
    let live = true;
    void readServerAdministrator(session).then((value) => { if (live) setAdministrator(value); });
    return () => { live = false; };
  }, [ask, session]);
  return administrator;
}
