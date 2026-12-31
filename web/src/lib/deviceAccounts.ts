import { isPackagedClient } from "./packagedClient";
import { LOCAL_PROFILE_ID, listProfiles, reachedAt, subscribeProfiles, type ServerProfile } from "./profileRegistry";
import { accountShownBy, otherAccountsOn, otherServerAccountId, otherServerAccountOf } from "./otherServerAccounts";
import { openAccountOnServer, openProfile } from "./profileSwitch";
import { accountNamed } from "./productSignOut";
import { startRemoteSignOut, type SignOutTarget } from "./remoteSignOut";
import { signOutInApp } from "./signOutTurns";
import {
  accountOfProfileId,
  accountProfileId,
  listServerAccounts,
  openOtherAccount,
  signOutOfOtherAccount,
  subscribeServerAccounts,
  type ServerAccount,
} from "./serverAccounts";
import { serverIdentity } from "./serverOrigin";
import { subscribeServerLists } from "./switcherLists";

// The accounts signed in on this device — on this server and on others — as
// one list every app reads: the pages' workspace menu today, the messenger's
// and the drive's switchers later. Signing in, adding an account and signing
// out are the server's own screens and this list's (components/auth/
// commonSignIn.ts); what each app's switcher draws of an account — the
// pages' workspaces, a messenger's workspaces — and how it looks is the
// app's. The list lives in this device's storage, one per web origin and one
// per desktop app (profileRegistry.ts holds the servers, serverAccounts.ts
// the accounts on each, the sign-ins authSessionStore.ts). The packaged apps
// keep the servers and their sign-ins in the secret storage as well
// (keptProfileList.ts), which phone apps, one a service, share among the
// apps of one maker, so one sign-in serves them all.

/** An account on this device besides the one the window is on. */
export type DeviceAccount = {
  /** Its ID in every app's switcher. */
  id: string;
  /** The server it is on: "local" for a desktop app's own, else the server's origin. */
  server: string;
  /** Its server as this device knows it; absent for this server's, which the window reads itself. */
  profile?: ServerProfile;
  /**
   * The account, where it is one of several signed in on its server; absent
   * for the account a server's profile shows alone (its email and name are
   * the profile's).
   */
  account?: ServerAccount;
};

/** The accounts on this device in the order they were added, and where the window's own falls among them. */
export type DeviceAccountList = {
  others: DeviceAccount[];
  /** How many of `others` come before the window's own account. */
  activeAt: number;
  /** The window's own server as this device knows it. */
  activeServer?: ServerProfile;
};

/**
 * The accounts on this device, the window's own (`userId` on this server)
 * apart: every other server's profile and each other account signed in
 * there, and the other accounts on this server, in the order they were added.
 */
export function listDeviceAccounts(userId: string): DeviceAccountList {
  const activeId = serverIdentity();
  const packaged = isPackagedClient();
  const listed = listProfiles();
  // A browser has no server of its own on the computer.
  const shown = listed.filter((profile) => packaged || profile.id !== LOCAL_PROFILE_ID);
  const server = shown.find((profile) => profile.id === activeId);
  const here = listServerAccounts();
  // A row with no account is where the window's own goes.
  // Another server with more than one account signed in shows each, in the order they were added there.
  const rows: Array<{ addedAt: number; account: DeviceAccount | null }> = shown
    .filter((profile) => profile.id !== activeId)
    .flatMap((profile) => [
      { addedAt: accountShownBy(profile)?.addedAt ?? profile.addedAt, account: { id: profile.id, server: profile.id, profile } },
      ...otherAccountsOn(profile).map((account) => ({
        addedAt: account.addedAt,
        account: { id: otherServerAccountId(profile.id, account.userId), server: profile.id, profile, account },
      })),
    ]);
  if (here.length > 1) {
    for (const account of here) {
      rows.push({ addedAt: account.addedAt, account: account.userId === userId ? null
        : { id: accountProfileId(account.userId), server: activeId, ...(server ? { profile: server } : {}), account } });
    }
  } else if (server) rows.push({ addedAt: server.addedAt, account: null });
  rows.sort((left, right) => left.addedAt - right.addedAt);
  const at = rows.findIndex((row) => !row.account);
  return {
    others: rows.flatMap((row) => row.account ?? []),
    activeAt: at < 0 ? rows.length : at,
    ...(server ? { activeServer: server } : {}),
  };
}

/** Calls `listener` when the accounts on this device, or the lists they show, change — here or in another tab or window. */
export function subscribeDeviceAccounts(listener: () => void): () => void {
  const stops = [subscribeServerLists(listener), subscribeProfiles(listener), subscribeServerAccounts(listener)];
  return () => { for (const stop of stops) stop(); };
}

/**
 * The account on another server an ID names: one of its other accounts, or
 * the account a server's own profile shows where others are signed in beside
 * it there — that one, not whichever the server opens in; else null.
 */
function accountOnServer(id: string): { server: string; userId: string } | null {
  const other = otherServerAccountOf(id);
  if (other) return other;
  const shown = accountShownBy(listProfiles().find((profile) => profile.id === id && profile.id !== serverIdentity()));
  return shown ? { server: id, userId: shown.userId } : null;
}

/** Opens an account of the list — at a workspace, at a page's address or making a workspace, where its app asks — in this window. */
export function openDeviceAccount(id: string, workspaceId = "", at = "", create = false): void {
  const account = accountOfProfileId(id);
  const there = account ? null : accountOnServer(id);
  if (account) void openOtherAccount(account, workspaceId, at, create);
  else if (there) void openAccountOnServer(there.server, there.userId, workspaceId, at, create);
  else openProfile(id, workspaceId, at, create);
}

/**
 * Signs an account of the list out, on its server too: as it asks on its own page, which the app goes to for it
 * (signOutTurns.ts), and a page a server serves goes to on this server (serverAccounts.ts) and on another (remoteSignOut.ts).
 */
export async function signOutOfDeviceAccount(id: string): Promise<void> {
  const account = accountOfProfileId(id);
  if (account) {
    if (isPackagedClient()) await signOutInApp({ profile: serverIdentity(), user: account });
    else signOutOfOtherAccount(account);
    return;
  }
  const there = accountOnServer(id);
  if (isPackagedClient()) await signOutInApp({ profile: there?.server ?? id, user: there?.userId ?? "" });
  else await startRemoteSignOut([there ? { server: there.server, user: there.userId } : id], false);
}

/**
 * Takes an account on another server off the list ("제거"), or every one signed in there with none named: signed out
 * there as above, and off the list even where that server isn't reached.
 */
export async function removeDeviceAccount(server: string, userId = ""): Promise<void> {
  if (isPackagedClient()) await signOutInApp({ profile: server, user: userId });
  else await startRemoteSignOut([{ server, removed: true, ...(userId ? { user: userId } : {}) }], false);
}

/**
 * Signs out of every account on this device, each asked about as its own "로그아웃" asks: the app goes to each in turn
 * (signOutTurns.ts); a page a server serves asks each other server's in turn, then its own here (remoteSignOut.ts).
 */
export async function signOutOfEveryAccount(): Promise<void> {
  if (isPackagedClient()) {
    await signOutInApp({ profile: "", user: "" });
    return;
  }
  const activeId = serverIdentity();
  const others = listProfiles().filter((profile) => profile.id !== activeId && profile.id !== LOCAL_PROFILE_ID);
  await startRemoteSignOut(others.flatMap((profile): SignOutTarget[] => {
    const shown = accountShownBy(profile);
    const named = (account: { name: string; email: string }) => [accountNamed(account), new URL(reachedAt(profile)).host].filter(Boolean).join(" · ");
    return shown ? [shown, ...otherAccountsOn(profile)].map((account) => ({ server: profile.id, user: account.userId, name: named(account) }))
      : [{ server: profile.id, name: named(profile) }];
  }), true);
}
