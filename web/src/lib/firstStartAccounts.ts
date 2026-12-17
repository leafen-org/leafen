import { desktopFirstRun } from "./desktopFirstRun";
import { serversKeptAtStart } from "./keptProfileList";
import { listProfiles } from "./profileRegistry";
import { openProfile } from "./profileSwitch";

// How long a first start waits for the app's secret storage to name the
// servers it keeps before it asks how to start: a keychain read takes
// milliseconds, and an Android app waits up to 1.5 s for its sibling apps'
// copy. One that answers later still adds them to the workspace menu.
const KEPT_WAIT_MS = 3_000;

/**
 * A phone's apps of one maker keep their servers' accounts in one store
 * (keptProfileList.ts), so signing in to one signs in to them all: an app
 * started for the first time where another one signed in already opens on
 * those accounts — the server added last, its workspace menu holding the
 * others — as if the person had signed in to it on the first screen, which
 * it doesn't ask. Where nothing is kept, where the computer's organization
 * names its server, where an agent's choice waits for the first screen, or
 * where an earlier phone app left its own server's data here (which the first
 * screen says stays, untouched), that screen asks as before. Says whether it
 * opened one.
 */
export async function openKeptAccountsOnFirstStart(): Promise<boolean> {
  let waited = 0;
  const kept = await Promise.race([
    serversKeptAtStart(),
    new Promise<string[]>((resolve) => { waited = window.setTimeout(() => resolve([]), KEPT_WAIT_MS); }),
  ]);
  window.clearTimeout(waited);
  const opening = listProfiles().filter((profile) => kept.includes(profile.id)).at(-1);
  if (!opening) return false;
  const state = await desktopFirstRun.state().catch(() => null);
  if (!state?.pending || state.managed?.serverUrl || state.request || state.leftData) return false;
  await desktopFirstRun.connectedToServer().catch(() => undefined);
  openProfile(opening.id);
  return true;
}
