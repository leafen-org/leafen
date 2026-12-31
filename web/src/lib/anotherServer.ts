import { useSyncExternalStore } from "react";
import { anotherServerHere, followServerHere, signInsServerHere } from "../../../shared-web/src/serverHere";
import { clearSessionIfCurrent, loadSession } from "./authSessionStore";
import { askServer, noteServerAway, serverAway } from "./serverAnswers";

// Another server answers at this address for now (shared-web serverHere.ts):
// to the pages their own is away, so what is written here waits on this
// device as while it is off, the band says why (AnotherServerBand.tsx), and
// it all goes on as the server is back, nothing pressed. Only the person
// leaves their sign-in for the server that is here: by the band, or by
// opening an address that signs in, sets up or invites here.

followServerHere(() => {
  if (anotherServerHere()) noteServerAway();
  else if (serverAway()) void askServer();
});

/** Follows whether another server than the page's sign-in's answers at its address. */
export function useAnotherServerHere(): boolean {
  return useSyncExternalStore(followServerHere, anotherServerHere, () => false);
}

/**
 * Lets go of the sign-ins this browser holds that the server at this address
 * didn't give, as someone opened it to sign in here. What the device keeps of
 * those accounts stays, to be sent once they sign in at their own again.
 */
export async function letGoOfAnothersSignIns(): Promise<void> {
  for (let session = loadSession(); session && !await signInsServerHere(session.token); session = loadSession()) {
    if (!await clearSessionIfCurrent(session, true)) return;
  }
}
