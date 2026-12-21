import { desktopFirstRun } from "./desktopFirstRun";
import { serversKeptAtStart, serversUnknownAtStart } from "./keptProfileList";
import { packagedCredentials } from "./packagedCredentials";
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
  const kept = await readInTime(serversKeptAtStart());
  const opening = listProfiles().filter((profile) => kept.includes(profile.id)).at(-1);
  if (!opening) return false;
  const state = await desktopFirstRun.state().catch(() => null);
  if (!state?.pending || state.managed?.serverUrl || state.request || state.leftData) return false;
  await desktopFirstRun.connectedToServer().catch(() => undefined);
  openProfile(opening.id);
  return true;
}

/**
 * A computer's app past its first screens, a server's terminal, that starts
 * at them all the same: its window's storage lost what it wrote last. The
 * engine writes it to the disk a while after (WebView2 tens of seconds), and
 * the app ended at once — all of it, as the task manager ends a program —
 * loses what it wrote since, a sign-in just made with it. The app's secret
 * storage keeps that sign-in and its server at once: the window opens on the
 * server its storage knew nothing of whose sign-in is kept there, the one
 * added last, as if it had stayed. A person who left their servers for this
 * computer's first screen keeps no sign-in there, and is asked as before;
 * so is one whose computer's organization names the server. Says whether it
 * opened one.
 */
export async function openSignInKeptBeyondWindow(): Promise<boolean> {
  const unknown = await readInTime(serversUnknownAtStart());
  if (!unknown.length) return false;
  const state = await desktopFirstRun.state().catch(() => null);
  if (!state || state.pending || state.ownServer || state.managed?.serverUrl || state.request) return false;
  const credentials = await packagedCredentials();
  if (!credentials) return false;
  for (const profile of listProfiles().filter((known) => unknown.includes(known.id)).reverse()) {
    if (!await credentials.load(profile.id).catch(() => "")) continue;
    openProfile(profile.id);
    return true;
  }
  return false;
}

// What the secret storage answers, or nothing once it took longer than a start waits.
async function readInTime(read: Promise<string[]>): Promise<string[]> {
  let waited = 0;
  const servers = await Promise.race([
    read,
    new Promise<string[]>((resolve) => { waited = window.setTimeout(() => resolve([]), KEPT_WAIT_MS); }),
  ]);
  window.clearTimeout(waited);
  return servers;
}
