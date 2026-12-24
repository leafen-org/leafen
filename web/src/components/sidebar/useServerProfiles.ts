import { useCallback, useEffect, useState } from "react";
import { isPackagedClient } from "@/lib/packagedClient";
import {
  listProfiles,
  LOCAL_PROFILE_ID,
  noteServerName,
  reachedAt,
  type ProfileApp,
  type ProfileListState,
  type ProfileWorkspace,
  type ServerProfile,
} from "@/lib/profileRegistry";
import {
  listDeviceAccounts,
  openDeviceAccount,
  signOutOfDeviceAccount,
  signOutOfEveryServer,
  signOutOfOtherServers,
  subscribeDeviceAccounts,
  type DeviceAccount,
} from "@/lib/deviceAccounts";
import { ownAccountOn } from "@/lib/otherServerAccounts";
import type { ServerAccount } from "@/lib/serverAccounts";
import { serverDisplayName, useServerNaming } from "@/lib/serverName";
import { serverIdentity, serverOrigin } from "@/lib/serverOrigin";
import { giveListKeys } from "@/lib/givenListKeys";
import { rememberActiveProfile } from "@/lib/activeProfileMemory";
import type { Session, Workspace } from "@/types";

// How long after a page starts, or an account is added here, its keys for other servers' pages are given.
const GIVE_KEYS_AFTER_MS = 3_000;

/** A profile as the workspace menu shows it. */
export type SwitcherProfile = {
  id: string;
  /** The packaged client's own server, which has no sign-in. */
  local: boolean;
  /**
   * The account as the menu names it: its email, or its name where it has
   * none; "" for this device and for a server not signed in on yet.
   */
  email: string;
  /**
   * The account as the menu shows it: its server — the person's
   * own name for it, else the server's name or alias — and the person's
   * name, the email only on hover; "" parts it doesn't know.
   */
  server: string;
  person: string;
  accountEmail: string;
  /** The server's host, for another server's profile. */
  host: string;
  workspaces: ProfileWorkspace[];
  /** Another server's apps, its workspaces with unread notifications and how its list was last read. */
  apps: ProfileApp[];
  unread: string[];
  listState: ProfileListState;
  /** Whether its list can be read: a list key in a page a server serves, a sign-in in the packaged client. */
  listed: boolean;
  /** The server profile an account's group is on, where its ID names the account. */
  serverId?: string;
  /** The account it shows, as its server knows it, where that is known here. */
  accountId?: string;
};

function hostOf(id: string): string {
  try {
    return new URL(id).host;
  } catch {
    return id;
  }
}

function switcherProfile(profile: ServerProfile, packaged: boolean): SwitcherProfile {
  const local = profile.id === LOCAL_PROFILE_ID;
  return {
    id: profile.id,
    local,
    email: local ? "" : profile.email || profile.name,
    server: profile.label || (local ? "" : serverDisplayName({ name: profile.serverName, alias: profile.serverAlias })),
    person: local ? "" : profile.name || profile.email,
    accountEmail: local ? "" : profile.email,
    host: local ? "" : hostOf(reachedAt(profile)),
    workspaces: profile.workspaces,
    apps: profile.apps,
    unread: profile.unread,
    listState: profile.listState,
    listed: local || (packaged ? Boolean(profile.email || profile.name) : Boolean(profile.listKey)),
    accountId: ownAccountOn(profile)?.userId,
  };
}

/** Another account on a server, a group of its own in the menu. */
function accountProfile(id: string, account: ServerAccount, server: ServerProfile | undefined, other: boolean): SwitcherProfile {
  return {
    id,
    local: false,
    email: account.email || account.name,
    server: server?.label || (server ? serverDisplayName({ name: server.serverName, alias: server.serverAlias }) : ""),
    person: account.name || account.email,
    accountEmail: account.email,
    host: hostOf(other && server ? reachedAt(server) : server?.address || serverOrigin()),
    workspaces: account.workspaces,
    apps: account.apps,
    unread: account.unread,
    listState: account.listEnded ? "unknown" : "",
    listed: !account.listEnded,
    accountId: account.userId,
    ...(other && server ? { serverId: server.id } : {}),
  };
}

/** An account of the device's list as the pages' workspace menu shows it (lib/deviceAccounts.ts). */
function menuProfile(entry: DeviceAccount, packaged: boolean, activeId: string): SwitcherProfile | null {
  if (entry.account) return accountProfile(entry.id, entry.account, entry.profile, entry.server !== activeId);
  return entry.profile ? switcherProfile(entry.profile, packaged) : null;
}

/**
 * The server profiles the workspace menu groups its workspaces by: the
 * active one, kept as it stands, and the others this client knows, all in
 * the order they were added — the active one where it was added (`activeAt`
 * others before it).
 * More than one account on a server shows as a group each, the active
 * server's and any other's (otherServerAccounts.ts).
 */
export function useServerProfiles({ session, workspaces, workspacesShown }: {
  session: Session;
  workspaces: Workspace[];
  /** Whether `workspaces` is a list read or kept, not the empty one before it. */
  workspacesShown: boolean;
}) {
  const activeId = serverIdentity();
  // The app has a server of its own on this computer; a browser is always on one's.
  const packaged = isPackagedClient();
  const local = packaged && activeId === LOCAL_PROFILE_ID;
  const [others, setOthers] = useState<SwitcherProfile[]>([]);
  const [activeAt, setActiveAt] = useState(0);
  // The person's own name for this server, read with the list as it changes,
  // not from storage at each drawing of the sidebar (some 20 ms of a route's
  // press at CPU ×2, 2026-11-14).
  const [activeLabel, setActiveLabel] = useState(() => listProfiles().find((profile) => profile.id === activeId)?.label ?? "");
  const userId = session.user.id;
  const refresh = useCallback(() => {
    setActiveLabel(listProfiles().find((profile) => profile.id === activeId)?.label ?? "");
    const list = listDeviceAccounts(userId);
    setActiveAt(list.activeAt);
    setOthers(list.others.flatMap((entry) => menuProfile(entry, packaged, activeId) ?? []));
  }, [activeId, packaged, userId]);
  // A page a server serves gives the other servers' pages a key of each
  // account signed in here a while after it starts or an account is added,
  // so going there by the menu finds them given (givenListKeys.ts).
  useEffect(() => {
    if (packaged) return undefined;
    const timer = window.setTimeout(() => { void giveListKeys(); }, GIVE_KEYS_AFTER_MS);
    return () => window.clearTimeout(timer);
  }, [packaged, userId]);
  // Other servers' lists come back while the menu shows them, and the
  // accounts themselves change from settings or another tab.
  useEffect(() => subscribeDeviceAccounts(refresh), [refresh]);

  useEffect(() => {
    // Before the list is drawn there is none to keep: what was kept stands, as
    // another tab or window shows it (2026-11-15: a reload kept this server's
    // and this account's workspaces as none for some 50 ms, and another
    // account's tab showed this one's group empty meanwhile).
    if (!workspacesShown) {
      refresh();
      return;
    }
    rememberActiveProfile(session, workspaces);
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- `session` changes with each renewed token
  }, [activeId, refresh, session.user.email, session.user.name, workspaces, workspacesShown]);

  // The active server's name, as its runtime settings say it.
  const naming = useServerNaming();
  useEffect(() => {
    if (naming) noteServerName(activeId, naming);
  }, [activeId, naming]);

  const active: SwitcherProfile = {
    id: activeId,
    local,
    email: local ? "" : session.user.email || session.user.name,
    server: activeLabel || (local || !naming ? "" : serverDisplayName(naming)),
    person: local ? "" : session.user.name || session.user.email,
    accountEmail: local ? "" : session.user.email,
    host: local ? "" : hostOf(serverOrigin()),
    workspaces: [],
    apps: [],
    unread: [],
    listState: "",
    listed: true,
  };

  // Opening and signing out are the device list's, every app's alike (lib/deviceAccounts.ts).
  const open = useCallback((profileId: string, workspaceId = "", at = "", create = false) => {
    openDeviceAccount(profileId, workspaceId, at, create);
  }, []);

  const signOut = useCallback((profileId: string) => {
    void signOutOfDeviceAccount(profileId).then(refresh);
  }, [refresh]);

  // Every other server account this app is signed in to, ended one by one.
  const signOutOthers = useCallback(async () => {
    await signOutOfOtherServers();
    refresh();
  }, [refresh]);

  // A page a server serves: each other server's accounts in turn, then here
  // (remoteSignOut.ts).
  const signOutEverywhere = useCallback(() => {
    void signOutOfEveryServer().then(refresh);
  }, [refresh]);

  return { active, activeAt, others, packaged, open, refresh, signOut, signOutOthers, signOutEverywhere };
}
