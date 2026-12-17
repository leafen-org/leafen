import { useEffect, useState } from "react";
import { carryLanguageToAddedAccount } from "@/i18n";
import { loadSession } from "./authSessionStore";
import { desktopFirstRun, type FirstRunState } from "./desktopFirstRun";
import { isPackagedClient } from "./packagedClient";
import { returnToLocalProfile } from "./profileSwitch";

// A space of one's own on this computer: the app's own server, beside the
// other servers' accounts. Signed in to a company server first, the app
// serves nothing here, and its own space is started from the workspace
// menu, from settings' server accounts, or from the screen of a server it
// can't reach — one way each time: this device starts serving and the
// window opens its own profile, at that server's first steps.

/**
 * Whether this device may start a Leafen of its own: it serves none yet, it
 * is a computer (a phone app runs no Leafen of its own) and the computer's
 * organization named no server for it (that computer's app holds that server
 * alone). Unknown, as an older shell's state, it may not.
 */
export function mayStartOwnSpace(state: FirstRunState): boolean {
  return state.ownServer === false && !state.phone && !state.managed?.serverUrl;
}

/**
 * Starts this device's own server where it serves none yet, then opens its
 * profile; the app's other tabs follow the start awake, as the first
 * screen's do. Its setup reads in the language of the account open now, as
 * an account being added does (carryLanguageToAddedAccount). Rejects when
 * the server couldn't be started.
 */
export async function openOwnSpaceHere(): Promise<void> {
  carryLanguageToAddedAccount(loadSession()?.user.id ?? "");
  await desktopFirstRun.startHere();
  returnToLocalProfile();
}

/**
 * Whether the workspace menu and settings offer to open a space of one's
 * own on this computer: in a computer's app (a phone app runs no Leafen of
 * its own) whose own space isn't among its accounts yet, where the
 * computer's organization named no server. Read once a list shows; a shell
 * that can't say offers none.
 */
export function useOwnSpaceOffer(listed: boolean): boolean {
  const [offer, setOffer] = useState(false);
  useEffect(() => {
    if (listed || !isPackagedClient()) {
      setOffer(false);
      return undefined;
    }
    let live = true;
    void desktopFirstRun.state().then((state) => {
      if (live) setOffer(!state.phone && !state.managed?.serverUrl);
    }, () => undefined);
    return () => { live = false; };
  }, [listed]);
  return offer;
}
