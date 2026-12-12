import type { SwitcherList } from "@/authWire.generated";
import type { Session } from "@/types";
import { otherSessionsIn } from "./authSessionStore";
import { appOf, LOCAL_PROFILE_ID, reachedAt, workspaceOf, type ServerProfile } from "./profileRegistry";
import { keepServerAccountsOf, serverAccountsOf, type ServerAccount } from "./serverAccounts";

// Another server's accounts beside the one its profile shows. The app keeps
// every account signed in on each of its servers (keptSignIns.ts), the active
// server's and every other's alike, and a page a server serves holds a list
// key of each (browserServerAccounts.ts), so the workspace menu and the
// server accounts show them all from whichever server the window is on —
// each its own group, as the active server's accounts are (serverAccounts.ts)
// — and one press opens that account there (profileSwitch.ts
// openAccountOnServer). A profile's own group is the account it shows: in
// the app the one used last there, in a browser the one its key reads.

const PREFIX = "account:";
// How long a server's account list waits for its answer, as its server's own list does (switcherLists.ts).
const LIST_WAIT_MS = 15_000;

/** The ID the workspace menu knows another server's account by. */
export function otherServerAccountId(server: string, userId: string): string {
  return `${PREFIX}${userId}@${server}`;
}

/** The server and account an ID of the workspace menu names, or null for any other ID. */
export function otherServerAccountOf(id: string): { server: string; userId: string } | null {
  if (!id.startsWith(PREFIX)) return null;
  const rest = id.slice(PREFIX.length);
  const at = rest.indexOf("@");
  return at > 0 && at < rest.length - 1 ? { userId: rest.slice(0, at), server: rest.slice(at + 1) } : null;
}

// The account a profile shows, among those kept there: the same email, or
// the same name where it has none (a server's list names its account by
// both, and the profile keeps what it named last).
function shownBy(profile: Pick<ServerProfile, "email" | "name">, account: ServerAccount): boolean {
  return profile.email ? account.email === profile.email : profile.name !== "" && account.name === profile.name;
}

function keptOn(profile: ServerProfile): { own: ServerAccount; others: ServerAccount[] } | null {
  const accounts = serverAccountsOf(profile.id);
  const own = ownAccountOn(profile);
  // Kept from before its server knew which account it shows, the list is not read as the server's.
  return own && accounts.length > 1 ? { own, others: accounts.filter((account) => account.userId !== own.userId) } : null;
}

/** The account a server's profile shows, among those kept of that server's accounts. */
export function ownAccountOn(profile: ServerProfile): ServerAccount | undefined {
  if (profile.id === LOCAL_PROFILE_ID || !(profile.email || profile.name)) return undefined;
  return serverAccountsOf(profile.id).find((account) => shownBy(profile, account));
}

/** The accounts signed in on another server besides the one its profile shows, in the order they were added. */
export function otherAccountsOn(profile: ServerProfile): ServerAccount[] {
  return keptOn(profile)?.others ?? [];
}

/** The account a profile shows, where other accounts are signed in beside it there; else null. */
export function accountShownBy(profile: ServerProfile | undefined): ServerAccount | null {
  return profile ? keptOn(profile)?.own ?? null : null;
}

/** The page address an account on another server was last at, "" where none is kept. */
export function accountPathOn(server: string, userId: string): string {
  return serverAccountsOf(server).find((account) => account.userId === userId)?.lastPath ?? "";
}

/** Drops an account from what the app keeps of another server's accounts. */
export function forgetAccountOn(server: string, userId: string): void {
  const accounts = serverAccountsOf(server);
  if (accounts.some((account) => account.userId === userId)) {
    keepServerAccountsOf(server, accounts.filter((account) => account.userId !== userId));
  }
}

async function listOf(profile: ServerProfile, session: Session): Promise<SwitcherList | "gone" | null> {
  try {
    const response = await fetch(new URL("/api/leafen/v1/switcher/list", reachedAt(profile)), {
      headers: { authorization: `Bearer ${session.token}` }, cache: "no-store", signal: AbortSignal.timeout(LIST_WAIT_MS),
    });
    if (response.status === 401) return "gone";
    return response.ok ? await response.json() as SwitcherList : null;
  } catch {
    return null;
  }
}

/**
 * Brings what the app keeps of another server's accounts up to date with the
 * sign-ins it keeps there (`held`, with the others beside it): each account
 * signed in there, its list as it answers now — the held one's already read
 * (`heldList`) — and none signed out since. One whose list isn't read keeps
 * what it showed; one its server no longer takes leaves the menu.
 */
export async function refreshAccountsOn(profile: ServerProfile, held: Session | null, heldList: SwitcherList | null): Promise<void> {
  const others = otherSessionsIn(held);
  const lists = await Promise.all(others.map((session) => listOf(profile, session)));
  const signedIn = held ? [{ ...held, otherSessions: undefined }, ...others] : [];
  const known = serverAccountsOf(profile.id);
  const next = signedIn.flatMap((session, index): ServerAccount[] => {
    const list = index === 0 ? heldList : lists[index - 1];
    if (list === "gone") return [];
    const before = known.find((account) => account.userId === session.user.id);
    const base: ServerAccount = before ?? {
      userId: session.user.id, email: session.user.email ?? "", name: session.user.name ?? "",
      workspaces: [], apps: [], unread: [], lastPath: "",
      // The first account on a server takes the server's place, as on its own page (rememberServerAccount).
      addedAt: known.length || index ? Date.now() + index : profile.addedAt,
    };
    return [list ? {
      ...base, email: list.account.email, name: list.account.name,
      workspaces: list.workspaces.flatMap((item) => workspaceOf(item) ?? []),
      apps: list.apps.flatMap((app) => appOf(app) ?? []),
      unread: list.workspaces.filter((item) => item.unread).map((item) => item.id),
    } : base];
  }).sort((left, right) => left.addedAt - right.addedAt);
  if (JSON.stringify(next) !== JSON.stringify(known)) keepServerAccountsOf(profile.id, next);
}
