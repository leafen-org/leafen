import type { SwitcherList } from "@/authWire.generated";
import type { Session } from "@/types";
import {
  addSession,
  dropOtherSession,
  followOtherSessions,
  loadSession,
  otherSessions,
  renewOtherSession,
  sameSessionSignIn,
  signedInAgain,
  switchToOtherSession,
} from "./authSessionStore";
import { carryLanguageToAddedAccount } from "@/i18n";
import { isPackagedClient, startPageOverAt } from "./packagedClient";
import {
  appOf,
  workspaceOf,
  type ProfileApp,
  type ProfileWorkspace,
} from "./profileRegistry";
import { forgetGivenKeysOf, handGivenKeysOn } from "./givenListKeys";
import { PAGES_PATH } from "./pagesEntrance";
import { markSignOutHere } from "./remoteSignOut";
import { keepPlaceThroughLeave, putBackKeptPlace } from "./reloadKeepingPlace";
import { serverIdentity, serverOrigin, serverScopedName, serverScopedNameFor } from "./serverOrigin";
import { goesToPlace, tabsWaitFor } from "./windowTab";
import { inWorkspaceOrder } from "./workspaceOrder";
import { requestWorkspaceCreate, requestWorkspaceOpen, workspaceOpenAsked } from "./startAsks";

// More than one account on the active server (a profile is a server and an
// account, 2026-09-24), by "내 다른 계정 추가": the account signed in now
// stays signed in while another signs in, and one is active at a time.
// authSessionStore.ts holds their sign-ins; here is what the workspace menu
// shows of each. Switching makes the other one active and starts the page
// over, as moving between servers does.

const ACCOUNTS_KEY = "leafen:v2:server-accounts";
const ADDING_KEY = "leafen:v2:adding-account";
const PROFILE_ID_PREFIX = "account:";
const MAX_PATH = 512;

export type ServerAccount = {
  userId: string;
  email: string;
  name: string;
  workspaces: ProfileWorkspace[];
  apps: ProfileApp[];
  unread: string[];
  /** The page address it was last at. */
  lastPath: string;
  addedAt: number;
  /** Another server's, in a page a server serves: its list key was taken back there, and its group offers to connect again (browserServerAccounts.ts). */
  listEnded?: true;
};

/** The ID the workspace menu knows another account on this server by. */
export function accountProfileId(userId: string): string {
  return `${PROFILE_ID_PREFIX}${userId}`;
}

/** The account on this server an ID of the workspace menu names, or "" for a server's or another server's account (otherServerAccounts.ts). */
export function accountOfProfileId(id: string): string {
  return id.startsWith(PROFILE_ID_PREFIX) && !id.includes("@") ? id.slice(PROFILE_ID_PREFIX.length) : "";
}

const listeners = new Set<() => void>();
const announce = () => { for (const listener of [...listeners]) listener(); };

/** Calls `listener` when the accounts on this server, or the adding of one, change — here or in another tab of the app. */
export function subscribeServerAccounts(listener: () => void): () => void {
  listeners.add(listener);
  const stop = followOtherSessions(listener);
  return () => {
    listeners.delete(listener);
    stop();
  };
}

function stored(name = serverScopedName(ACCOUNTS_KEY)): ServerAccount[] {
  try {
    const parsed = JSON.parse(localStorage.getItem(name) ?? "[]") as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed.flatMap((value: Partial<ServerAccount> | null) => typeof value?.userId === "string" ? [{
      userId: value.userId,
      email: typeof value.email === "string" ? value.email : "",
      name: typeof value.name === "string" ? value.name : "",
      workspaces: (Array.isArray(value.workspaces) ? value.workspaces : []).flatMap((item) => workspaceOf(item) ?? []),
      apps: (Array.isArray(value.apps) ? value.apps : []).flatMap((item) => appOf(item) ?? []),
      unread: (Array.isArray(value.unread) ? value.unread : []).filter((id) => typeof id === "string"),
      lastPath: typeof value.lastPath === "string" && value.lastPath.startsWith("/") ? value.lastPath.slice(0, MAX_PATH) : "",
      addedAt: typeof value.addedAt === "number" && Number.isFinite(value.addedAt) ? value.addedAt : 0,
      ...(value.listEnded === true ? { listEnded: true as const } : {}),
    }] : []);
  } catch {
    return [];
  }
}

function save(accounts: ServerAccount[], name = serverScopedName(ACCOUNTS_KEY)): void {
  try {
    localStorage.setItem(name, JSON.stringify(accounts));
  } catch {
    // The menu shows what it knew; nothing else depends on it.
  }
  announce();
}

/**
 * What the app keeps of the accounts on another of its server profiles, as
 * that server's page kept them while it was active there: one page origin
 * holds every profile's (serverScopedName).
 */
export function serverAccountsOf(identity: string): ServerAccount[] {
  return stored(serverScopedNameFor(ACCOUNTS_KEY, identity)).sort((left, right) => left.addedAt - right.addedAt);
}

/** Keeps another profile's accounts as they stand now (otherServerAccounts.ts). */
export function keepServerAccountsOf(identity: string, accounts: ServerAccount[]): void {
  save(accounts, serverScopedNameFor(ACCOUNTS_KEY, identity));
}

function blank(session: Session, addedAt: number): ServerAccount {
  return {
    userId: session.user.id, email: session.user.email ?? "", name: session.user.name ?? "",
    workspaces: [], apps: [], unread: [], lastPath: "", addedAt,
  };
}

function update(userId: string, change: (account: ServerAccount) => ServerAccount): void {
  const accounts = stored();
  if (accounts.some((account) => account.userId === userId)) {
    save(accounts.map((account) => account.userId === userId ? change(account) : account));
  }
}

/** The accounts signed in on this server, the active one among them, in the order they were added. */
export function listServerAccounts(): ServerAccount[] {
  const known = stored();
  return [loadSession(), ...otherSessions()].flatMap((session) => session
    ? [known.find((account) => account.userId === session.user.id) ?? blank(session, Date.now())] : [])
    .sort((left, right) => left.addedAt - right.addedAt);
}

/** Keeps what the active account looks like; the first on this server takes the server's place in the menu. */
export function rememberServerAccount(session: Session, workspaces: ProfileWorkspace[], firstAddedAt: number): void {
  const accounts = stored();
  const known = accounts.find((account) => account.userId === session.user.id);
  const next = {
    ...(known ?? blank(session, accounts.length ? Date.now() : firstAddedAt)),
    email: session.user.email ?? "", name: session.user.name ?? "", workspaces,
  };
  if (JSON.stringify(known) === JSON.stringify(next)) return;
  save(known ? accounts.map((account) => account === known ? next : account) : [...accounts, next]);
}

/** Whether another account on this server is signed in here, whose own sign-in can keep what it changes. */
export function otherAccountSignedIn(userId: string): boolean {
  return otherSessions().some((session) => session.user.id === userId);
}

/**
 * Keeps the order another account on this server dragged its workspaces to
 * in the menu: with that account, by its own sign-in, as its own menu would
 * (internal/app/account_workspace_order.go), and in what the menu shows of it
 * at once. One not signed in here keeps none.
 */
export function keepOtherAccountWorkspaceOrder(userId: string, workspaceIds: readonly string[]): void {
  const session = otherSessions().find((other) => other.user.id === userId);
  if (!session) return;
  update(userId, (account) => ({ ...account, workspaces: inWorkspaceOrder(account.workspaces, workspaceIds) }));
  void (async () => {
    try {
      const response = await fetch(new URL("/api/leafen/v1/account/workspace-order", serverOrigin()), {
        method: "PUT", cache: "no-store",
        headers: { "content-type": "application/json", authorization: `Bearer ${session.token}` },
        body: JSON.stringify({ workspaceIds }),
      });
      const renewed = response.headers.get("x-leafen-session-token");
      if (renewed) await renewOtherSession(session, renewed);
    } catch {
      // The menu shows the order here; the account's list, read again, brings back the one it keeps.
    }
  })();
}

/** Drops an account from the menu, once signed out, and the list keys given for it (givenListKeys.ts). */
export function forgetServerAccount(userId: string): void {
  forgetGivenKeysOf(userId);
  const accounts = stored();
  if (accounts.some((account) => account.userId === userId)) save(accounts.filter((account) => account.userId !== userId));
}

/**
 * Where an account goes on: the page it was last at, else the pages' start —
 * it is opened from the pages' own menus, not the root's chooser (lib/pagesEntrance.ts).
 */
export function serverAccountPath(userId: string): string {
  return stored().find((account) => account.userId === userId)?.lastPath || PAGES_PATH;
}

function rememberPathOf(session: Session | null): void {
  if (!session) return;
  const path = `${window.location.pathname}${window.location.search}`.slice(0, MAX_PATH);
  update(session.user.id, (account) => ({ ...account, lastPath: path }));
}

/** Ends a sign-in on its server, which otherwise ends when it runs out. */
export async function endSignIn(address: string, session: Session): Promise<void> {
  if (!session.sessionId) return;
  try {
    await fetch(new URL(`/api/leafen/v1/account/sessions/${encodeURIComponent(session.sessionId)}`, address), {
      method: "DELETE",
      headers: { authorization: `Bearer ${session.token}` },
    });
  } catch {
    // The sign-in ends on that server when it runs out.
  }
}

/** Whether this tab is signing in another account, which survives a provider's redirect. */
export function addingAccount(): boolean {
  try {
    return sessionStorage.getItem(ADDING_KEY) === "1";
  } catch {
    return false;
  }
}

function setAdding(adding: boolean): void {
  if (addingAccount() === adding) return;
  try {
    if (adding) sessionStorage.setItem(ADDING_KEY, "1");
    else sessionStorage.removeItem(ADDING_KEY);
  } catch {
    // The account signs in or is left in this load.
  }
  announce();
}

/**
 * Starts signing in another account in this tab; its screens before it has
 * a language read in the one the account signed in now chose (carryLanguageToAddedAccount).
 */
export function beginAddingAccount(): void {
  carryLanguageToAddedAccount(loadSession()?.user.id ?? "");
  setAdding(true);
}
export function endAddingAccount(): void { setAdding(false); }

/** Takes the sign-in of the account being added; the one signed in now stays beside it. */
export async function addAccountSession(next: Session, isCurrent: () => boolean): Promise<boolean> {
  const current = loadSession();
  rememberPathOf(current);
  // The same account signing in again: this sign-in takes the earlier one's place.
  const earlier = [current, ...otherSessions()].flatMap((session) => (
    session && session.user.id === next.user.id && !sameSessionSignIn(session, next) ? [session] : []
  ));
  if (!await addSession(next, isCurrent)) return false;
  // The list keys the earlier one gave go on with this one before it ends.
  if (earlier.length) void handGivenKeysOn(next).then(() => Promise.all(earlier.map((session) => endSignIn(serverOrigin(), session))));
  return true;
}

/**
 * Makes another account on this server the active one and opens it where it
 * was. What is open over the page is let go with it, or "kept" for the
 * account leaving, which a page that goes "back" to it opens with again
 * (reloadKeepingPlace.ts).
 */
export async function openOtherAccount(userId: string, workspaceId = "", at = "", create = false, place: "let go" | "kept" | "back" = "let go"): Promise<void> {
  const leaving = loadSession();
  rememberPathOf(leaving);
  // A workspace asked for opens on the pages' start (lib/pagesEntrance.ts).
  const path = at || (workspaceId ? PAGES_PATH : serverAccountPath(userId));
  if (!await switchToOtherSession(userId)) {
    forgetServerAccount(userId);
    return;
  }
  goesToPlace({ profile: serverIdentity(), user: userId, workspace: workspaceId });
  requestWorkspaceOpen(workspaceId);
  if (create) requestWorkspaceCreate();
  if (place === "kept") keepPlaceThroughLeave(leaving?.user.id);
  else if (place === "let go") putBackKeptPlace(null);
  startPageOverAt(path);
}

let handed = "";

/** The account another server's page asked this one to open in (switcherLists.ts handOffUrl). */
export function noteHandedAccount(userId: string): void {
  handed = userId.slice(0, 64);
}

/**
 * Makes the account another server's page asked for the one used here, as
 * the page starts, where it is signed in here; asked to open nothing else,
 * it opens where that account was last here, as switching here does.
 */
export async function openHandedAccount(): Promise<void> {
  const userId = handed;
  handed = "";
  if (!userId || isPackagedClient() || loadSession()?.user.id === userId) return;
  if (!otherSessions().some((session) => session.user.id === userId)) return;
  const asked = `${window.location.pathname}${window.location.search}${window.location.hash}` !== "/" || workspaceOpenAsked() !== "";
  if (!await switchToOtherSession(userId).catch(() => false) || asked) return;
  const path = serverAccountPath(userId);
  if (path !== "/") window.history.replaceState(null, "", path);
}

/**
 * Signs out of another account on this server through its own page, where its
 * unsent changes and its way back in are asked about as any account's are
 * (useProductSignOut.ts) — the pages' entrance, as the pages ask it
 * (lib/pagesEntrance.ts); the page then goes on in the account it came from,
 * with what was open over it — the settings window whose "제거" this is
 * (reloadKeepingPlace.ts) — whether that account ended or was kept.
 */
export function signOutOfOtherAccount(userId: string): void {
  markSignOutHere("one", loadSession()?.user.id ?? "");
  void openOtherAccount(userId, "", PAGES_PATH, false, "kept");
}

/**
 * Asks for each other account's list with its own sign-in. One the server no
 * longer takes leaves the menu, and is added again: its tabs in the app's
 * window wait for that, as the active account's do (tabsWaitFor); one that
 * can't be read keeps what it showed, which is what it last knew as the
 * active account.
 */
export async function refreshOtherAccountLists(): Promise<void> {
  await Promise.all(otherSessions().map(refreshOtherAccountList));
}

/**
 * Reads another account's list again, as above: the app was refused the
 * sign-in it keeps for that account as a tab of it signed in again
 * (desktop/window_tab_goes.go), which this learns is over or not.
 */
export async function checkOtherAccount(userId: string): Promise<void> {
  const session = otherSessions().find((other) => other.user.id === userId);
  if (session) await refreshOtherAccountList(session);
}

async function refreshOtherAccountList(session: Session): Promise<void> {
  try {
    const response = await fetch(new URL("/api/leafen/v1/switcher/list", serverOrigin()), {
      headers: { authorization: `Bearer ${session.token}` }, cache: "no-store",
    });
    const renewed = response.headers.get("x-leafen-session-token");
    if (renewed) await renewOtherSession(session, renewed);
    if (response.status === 401) {
      if (await signedInAgain(session)) return;
      await tabsWaitFor(session.user.id);
      await dropOtherSession(session);
      forgetServerAccount(session.user.id);
      return;
    }
    if (!response.ok) return;
    const list = await response.json() as SwitcherList;
    const accounts = stored();
    const known = accounts.find((account) => account.userId === session.user.id) ?? blank(session, Date.now());
    const next: ServerAccount = {
      ...known,
      email: list.account.email, name: list.account.name,
      workspaces: list.workspaces.flatMap((item) => workspaceOf(item) ?? []),
      apps: list.apps.flatMap((app) => appOf(app) ?? []),
      unread: list.workspaces.filter((item) => item.unread).map((item) => item.id),
    };
    save([...accounts.filter((account) => account.userId !== session.user.id), next]);
  } catch {
    // It keeps what it showed.
  }
}
