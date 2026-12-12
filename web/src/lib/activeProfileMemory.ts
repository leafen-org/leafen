import { request } from "@/apiTransport";
import type { SwitcherList } from "@/authWire.generated";
import type { Session } from "@/types";
import { isPackagedClient } from "./packagedClient";
import { listProfiles, LOCAL_PROFILE_ID, rememberProfile, type ProfileWorkspace } from "./profileRegistry";
import { rememberServerAccount } from "./serverAccounts";
import { serverIdentity } from "./serverOrigin";

// How often the start screen reads its own account's list again, as the other servers' are read (switcherLists.ts).
const READ_EVERY_MS = 30_000;

/**
 * Keeps what the active server's account looks like — its email, name and
 * workspaces as read there — among the server accounts this client knows,
 * whatever shows them: the workspace menu over the pages, the desktop
 * app's start screen in their place. Once another server is opened, that is
 * what names this one beside it (its group in the menu, its choice on the
 * start screen). An app's own workspace isn't one of its workspaces, as
 * another server's list leaves it out too. The app's own server keeps its
 * workspaces only: it has no account to name.
 */
export function rememberActiveProfile(session: Session, workspaces: readonly (ProfileWorkspace & { appInstallId?: string })[]): void {
  const activeId = serverIdentity();
  const local = isPackagedClient() && activeId === LOCAL_PROFILE_ID;
  const kept = workspaces.filter((item) => !item.appInstallId).map((item) => ({
    id: item.id,
    name: item.name,
    ...(item.icon ? { icon: item.icon } : {}),
    ...(item.guest ? { guest: true } : {}),
  }));
  rememberProfile({
    id: activeId,
    email: local ? "" : session.user.email,
    name: local ? "" : session.user.name,
    workspaces: kept,
  });
  if (!local) {
    rememberServerAccount(session, kept, listProfiles().find((profile) => profile.id === activeId)?.addedAt ?? Date.now());
  }
}

let lastRead = 0;

/**
 * Reads the active account's whole list where the other accounts on its
 * server are read (serverAccounts.ts, refreshOtherAccountLists), with its own
 * sign-in, and keeps it: every workspace it is in and every one it is a guest
 * in — not the first window of its start (/bootstrap), which holds its first
 * hundred workspaces and its guest ones only once its own pages are through.
 * For a screen with no workspace menu to keep it (the desktop app's start
 * screen), as it opens, as it shows again and as the server answers again
 * after it didn't, at most every 30 seconds unless forced. A list that can't
 * be read — the server's lists turned off, no answer — leaves what was kept.
 */
export async function refreshActiveProfileList(session: Session, signal?: AbortSignal, force = false): Promise<void> {
  const now = Date.now();
  if (!force && now - lastRead < READ_EVERY_MS) return;
  lastRead = now;
  try {
    const list = await request<SwitcherList>("/switcher/list", { signal }, session);
    if (signal?.aborted || list.account.id !== session.user.id) return;
    rememberActiveProfile(session, list.workspaces);
  } catch {
    // What was kept stands.
  }
}
