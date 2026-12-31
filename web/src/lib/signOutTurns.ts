import { signOutPressedHere, SIGN_OUT_PATH } from "@/components/auth/commonSignIn";
import { forgetSessionOf, loadSession, otherSessions, otherSessionsIn, sessionFromStored } from "./authSessionStore";
import { changeKeptSignIn } from "./keptSignIns";
import { forgetAccountOn } from "./otherServerAccounts";
import { startPageOverAt } from "./packagedClient";
import { accountNamed } from "./productSignOut";
import { activeProfileId, forgetProfile, listProfiles, LOCAL_PROFILE_ID, reachedAt } from "./profileRegistry";
import { openAccountOnServer, openProfile, returnToLocalProfile } from "./profileSwitch";
import { keepPlaceThroughLeave } from "./reloadKeepingPlace";
import { serverAccountsOf } from "./serverAccounts";
import { forgetStillSignedIn, noteStillSignedIn, tellStillSignedIn } from "./stillSignedIn";
import { inTab, openInTab } from "./windowTab";

// Signing out of accounts from a page of the app's that isn't theirs: another
// account of the menu or of the settings' server accounts, on this server or
// another, or all of them. Each account signs out as its own "Log out" does,
// on its own page (components/auth/SignOutPage.tsx): it is asked about what
// isn't sent yet and about its way back in, its sign-in ends on its server,
// and this device keeps no copy of it. So the window's page goes to one
// account after another, then back to where it was, or, after all of them, to
// this device's own profile, which has no sign-in to end. An account the
// person keeps there ends it: it and those after it stay, which a log out of
// all accounts says (stillSignedIn.ts). A browser's page has no other
// server's sign-in to go through and visits their pages instead
// (remoteSignOut.ts).
//
// In a window with tabs its own page does it, not the tab it was asked in
// (desktop/window_tab_signs_out.go): a tab goes with its account, and with
// the tab went the turns of all the others, which stayed signed in unsaid.

const KEY = "leafen:v2:sign-out-turns";

type Account = { profile: string; user: string; name: string };
/** Where the page goes back to, as the account it was in, and the tab of the window's it was asked in. */
type Back = { profile: string; user: string; at: string; tab: string; tabAt: string };
type Turns = { now: Account | null; left: Account[]; profiles: string[]; back: Back | null };

/** Whose accounts sign out: one's, on its server's profile; every one there (no `user`); or all in the app (no `profile` either). */
export type SignsOut = { profile: string; user: string };
/** The tab it was asked in, by its id, and the place it shows. */
export type AskedInTab = { tab: string; path: string };

function read(): Turns | null {
  try {
    const kept = JSON.parse(window.sessionStorage.getItem(KEY) ?? "null") as Turns | null;
    return kept && Array.isArray(kept.left) && Array.isArray(kept.profiles) ? kept : null;
  } catch {
    return null;
  }
}

function write(turns: Turns | null): void {
  if (turns) window.sessionStorage.setItem(KEY, JSON.stringify(turns));
  else window.sessionStorage.removeItem(KEY);
}

// Who is signed in on one of the app's servers, as the app keeps it; null where that can't be read now.
async function accountsOn(profile: string): Promise<Account[] | null> {
  const here = profile === activeProfileId();
  const value = here ? "" : await changeKeptSignIn(profile, () => undefined).catch(() => undefined);
  if (value === undefined) return null;
  const kept = sessionFromStored(value);
  const held = here ? [loadSession(), ...otherSessions()] : [kept, ...otherSessionsIn(kept)];
  return held.flatMap((session) => (session ? [{ profile, user: session.user.id, name: accountNamed(session.user) }] : []));
}

// The app's own server keeps the account this computer is used with: the one signed in there first.
function thisComputers(accounts: Account[]): string {
  const first = serverAccountsOf(LOCAL_PROFILE_ID).find(({ userId }) => accounts.some(({ user }) => user === userId));
  return first?.userId ?? accounts[0]?.user ?? "";
}

/** Signs these accounts of the app's out, one after another. */
export async function signOutInApp({ profile, user }: SignsOut, asked: AskedInTab = { tab: "", path: "" }): Promise<void> {
  // The server in use first: what the person sees then is its own page's question, if it has one.
  const active = activeProfileId();
  const profiles = profile ? [profile] : [active, ...listProfiles().map(({ id }) => id).filter((id) => id !== active)];
  const found = await Promise.all(profiles.map(async (id) => {
    const all = await accountsOn(id);
    const own = all && !profile && id === LOCAL_PROFILE_ID ? thisComputers(all) : "";
    return { id, accounts: all?.filter((one) => (user ? one.user === user : one.user !== own)) ?? null };
  }));
  const accounts = found.flatMap((one) => one.accounts ?? []);
  // Nobody there to sign out, or nobody that can be read: off the list, whatever is kept for it let go of.
  if (profile && !accounts.length) {
    if (user) forgetAccountOn(profile, user);
    else if (profile !== LOCAL_PROFILE_ID) {
      await changeKeptSignIn(profile, () => null, true).catch(() => undefined);
      forgetSessionOf(profile);
      forgetProfile(profile);
    }
    return;
  }
  if (inTab()) {
    const { Call } = await import("@wailsio/runtime");
    await Call.ByName("main.Tabs.SignOut", profile, user);
    return;
  }
  // One name on two servers is told apart by the server.
  const servers = new Set(accounts.map((one) => one.profile));
  const host = (id: string) => {
    const known = listProfiles().find((one) => one.id === id);
    return known && id !== LOCAL_PROFILE_ID ? new URL(reachedAt(known)).host : "";
  };
  forgetStillSignedIn();
  // Whoever is kept where that can't be read stays, named by the server.
  noteStillSignedIn({ stays: found.flatMap((one) => (one.accounts ? [] : host(one.id) || [])) });
  const { pathname, search } = window.location;
  // What is open over the page comes back with it: the settings window whose "제거" this is.
  if (profile) keepPlaceThroughLeave();
  write({
    now: null, profiles: profiles.filter((id) => id !== LOCAL_PROFILE_ID),
    left: accounts.map((one) => ({ ...one, name: [one.name, servers.size > 1 ? host(one.profile) : ""].filter(Boolean).join(" · ") })),
    back: profile ? { profile: active, user: loadSession()?.user.id ?? "", at: `${pathname}${search}`, tab: asked.tab, tabAt: asked.path } : null,
  });
  await goOn();
}

/** Whether this page signs its account out in such a turn. */
export function signingOutInTurn(): boolean {
  const now = read()?.now;
  return Boolean(now) && now?.profile === activeProfileId() && now.user === loadSession()?.user.id;
}

/** The account whose turn it was signed out, its server having heard of it or not: the next one's turn, or the end. */
export async function goOnSigningOut(heard: boolean): Promise<void> {
  const turns = read();
  if (!turns) return;
  if (!heard && turns.now) noteStillSignedIn({ open: [turns.now.name] });
  await goOn();
}

/** The person kept the account whose turn it is: it and the ones after it stay. */
export async function stopSigningOut(): Promise<void> {
  const turns = read();
  write(null);
  if (!turns) return;
  if (turns.back) {
    tellStillSignedIn(true);
    await goBack(turns.back);
    return;
  }
  noteStillSignedIn({ stays: [turns.now, ...turns.left].flatMap((account) => account?.name ?? []) });
  tellStillSignedIn(true);
  startPageOverAt("/");
}

async function goOn(): Promise<void> {
  for (let turns = read(); turns?.left.length; turns = read()) {
    const [now, ...left] = turns.left;
    write({ ...turns, now, left });
    // One signed out elsewhere meanwhile has no turn.
    if (await openAccountOnServer(now.profile, now.user, "", signOutPressedHere(SIGN_OUT_PATH))) return;
  }
  const { profiles = [], back = null } = read() ?? {};
  write(null);
  // A server nobody is signed in on any more leaves the list with its last account.
  for (const profile of profiles) if ((await accountsOn(profile))?.length === 0) forgetProfile(profile);
  tellStillSignedIn(true);
  if (back) await goBack(back);
  else returnToLocalProfile();
}

async function goBack({ profile, user, at, tab, tabAt }: Back): Promise<void> {
  if (tab) await openInTab(tabAt || "/", tab).catch(() => undefined);
  if (user && await openAccountOnServer(profile, user, "", at)) return;
  // It was the account that left, or nobody was signed in there: another account there, or this device's own.
  if ((await accountsOn(profile))?.length !== 0 || (!user && listProfiles().some(({ id }) => id === profile))) openProfile(profile, "", "/");
  else returnToLocalProfile();
}
