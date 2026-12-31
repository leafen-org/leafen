import { carryLanguageToAddedAccount } from "@/i18n";
import { loadSession } from "./authSessionStore";
import { keptWithActive } from "./keptSignInOrder";
import { changeKeptSignIn } from "./keptSignIns";
import { isPackagedClient, startPageOverAt } from "./packagedClient";
import { accountPathOn, forgetAccountOn } from "./otherServerAccounts";
import {
  addServerProfile,
  listProfiles,
  LOCAL_PROFILE_ID,
  profileAddress,
  rememberLastPath,
  setActiveProfileId,
} from "./profileRegistry";
import { beginAddingAccount } from "./serverAccounts";
import { serverIdentity } from "./serverOrigin";
import { givenKeysSettling } from "./givenListKeys";
import { requestWorkspaceCreate, requestWorkspaceOpen } from "./startAsks";
import { handOffUrl } from "./switcherLists";
import { goesToPlace } from "./windowTab";

// How long a switch to another server's page waits for this server's keys being given it (givenListKeys.ts).
const KEYS_WAIT_MS = 800;

// Moving between server profiles, one active at a time.

/**
 * Opens another profile where it was last. A packaged client makes it the
 * active profile and starts its page over, which ends everything of the
 * profile before it (requests, files, realtime, documents and the outbox);
 * a page a server serves goes to the other server, which signs in there.
 * `addAccount` opens it at signing in another account there, as its own
 * "내 다른 계정 추가" does (serverAccounts.ts): the tab keeps that across its start
 * over, and another server's page takes it with the hand-over. `account`,
 * one signed in there, is the one another server's page opens in, as the app
 * does the one used last there.
 * The screens it meets before an account there has a language — its sign-in,
 * an invitation, a setup — read in the language of the account signed in
 * here, not the device's, however it is opened (2026-12-02: another server's
 * sign-in read in the app's Arabic as the account was added, and in the Mac's
 * Korean when opened again from the settings' server accounts).
 */
export function openProfile(profileId: string, workspaceId = "", at = "", create = false, addAccount = false, account = ""): void {
  if (typeof window === "undefined") return;
  rememberLastPath(serverIdentity(), window.location.pathname);
  carryLanguageToAddedAccount(loadSession()?.user.id ?? "");
  const target = listProfiles().find((profile) => profile.id === profileId);
  const path = at || (workspaceId ? "/" : target?.lastPath || "/");
  if (isPackagedClient()) {
    setActiveProfileId(profileId);
    goesToPlace({ profile: profileId, user: account, workspace: workspaceId });
    requestWorkspaceOpen(workspaceId);
    if (create) requestWorkspaceCreate();
    if (addAccount) beginAddingAccount();
    startPageOverAt(path);
    return;
  }
  // The other server's page, where it is reached now, takes the workspace and the list keys this page knows —
  // with those being given it now, which it waits for a moment.
  const go = () => window.location.assign(handOffUrl(profileAddress(profileId), path, workspaceId, create, addAccount, account));
  const giving = givenKeysSettling();
  if (!giving) go();
  else void Promise.race([giving, new Promise((resolve) => { window.setTimeout(resolve, KEYS_WAIT_MS); })]).then(go);
}

/**
 * Opens an account signed in on another of the app's servers where it was
 * last: it becomes the one used there — the one that server's page opens in,
 * with the others kept beside it — and the app opens that server. One no
 * longer kept there leaves the menu, and nothing opens. A page a server
 * serves goes to that server's page, which opens in that account where it
 * was last there. Says whether it went.
 */
export async function openAccountOnServer(profileId: string, userId: string, workspaceId = "", at = "", create = false): Promise<boolean> {
  if (!isPackagedClient()) {
    openProfile(profileId, workspaceId, at || "/", create, false, userId);
    return true;
  }
  const change = { found: false, usedLast: false };
  await changeKeptSignIn(profileId, (now) => {
    const made = keptWithActive(now, userId);
    change.found = made.found;
    change.usedLast = made.usedLast;
    return made.value;
  }).catch(() => undefined);
  if (!change.found) {
    forgetAccountOn(profileId, userId);
    return false;
  }
  // The one used last there goes where its server was last; another where it was.
  openProfile(profileId, workspaceId, at || (workspaceId || change.usedLast ? "" : accountPathOn(profileId, userId)), create, false, userId);
  return true;
}

/**
 * Goes to the server this one's data moved to (a whole-server move or a
 * standby that took over): the app opens it as one of its profiles, added
 * when it isn't one yet; a page a server serves goes there. `path` is where
 * on it, its front page or, in the app, where it was last without one.
 */
export function openMovedServer(origin: string, path = ""): void {
  if (typeof window === "undefined") return;
  if (!isPackagedClient()) {
    window.location.assign(`${origin}${path}`);
    return;
  }
  const profile = addServerProfile(origin);
  if (profile) openProfile(profile.id, "", path);
}

/** The way back to the app's own profile from another server's sign-in. */
export function returnToLocalProfile(): void {
  setActiveProfileId(LOCAL_PROFILE_ID);
  window.location.assign("/");
}

// Asked from a server that can't be reached: the first screen opens at its
// sign-in, for another server's address (components/auth/SignInWaiting.tsx).
const FIRST_SCREEN_SIGN_IN_KEY = "leafen:first-screen-sign-in";

/** Back to the app's first screen, opened at signing in to another server. */
export function returnToFirstScreenSignIn(): void {
  try {
    window.sessionStorage.setItem(FIRST_SCREEN_SIGN_IN_KEY, "1");
  } catch {
    // Kept nowhere, the first screen opens at its first question.
  }
  returnToLocalProfile();
}

let firstScreenSignIn: boolean | null = null;

/** Whether the first screen opens at signing in (returnToFirstScreenSignIn): asked once a page load, the same answer after. */
export function takeFirstScreenSignIn(): boolean {
  if (firstScreenSignIn !== null) return firstScreenSignIn;
  try {
    firstScreenSignIn = window.sessionStorage.getItem(FIRST_SCREEN_SIGN_IN_KEY) === "1";
    window.sessionStorage.removeItem(FIRST_SCREEN_SIGN_IN_KEY);
  } catch {
    firstScreenSignIn = false;
  }
  return firstScreenSignIn;
}
