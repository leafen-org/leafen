import { useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { i18next } from "@/i18n";

/**
 * People's name wherever the app says it — its title, its bar's path and
 * window, its peek, a profile's path, the share window's note of where a
 * person's page gets its access, the "moved to" line: the name its data
 * source keeps, which its workspace's owner may change (from its title, or
 * an agent through MCP or the API), so every place names it as search, the
 * library, a mention and an agent's fetch do; while it keeps the name the
 * server gave it, "People", the reader's own language names it. People's
 * name is kept as any database's: the workspace's owners edit it and its
 * members read it, and its title is open to type on for its owner, "People"
 * its placeholder.
 */
export const PEOPLE_SERVER_NAME = "People";

// By workspace, as People's reads give it; the last remembered is the
// workspace on screen, for the places that name no workspace.
const names = new Map<string, string>();
let lastWorkspace = "";
const listeners = new Set<() => void>();

export function rememberPeopleDatabaseName(workspaceId: string, title: string | undefined) {
  if (!workspaceId) return;
  const name = (title ?? "").trim();
  if (names.get(workspaceId) === name && lastWorkspace === workspaceId) return;
  names.set(workspaceId, name);
  lastWorkspace = workspaceId;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function shownName(stored: string | undefined, own: string) {
  return stored && stored !== PEOPLE_SERVER_NAME ? stored : own;
}

/**
 * People's name as the app shows it: its workspace's, or the one on
 * screen's; `read`, a name a read gave with it (a favorite's), until the
 * workspace's is known.
 */
export function usePeopleDatabaseName(workspaceId?: string, read?: string) {
  const { t } = useTranslation("peopleProfiles");
  const stored = useSyncExternalStore(subscribe, () => names.get(workspaceId || lastWorkspace));
  return shownName(stored ?? read, t("people"));
}

/** People's name as a list says it, by the title its record keeps (`title`): the reader's own word for it while that is the server's. */
export function peopleNameAsRead(title: string) {
  return title === PEOPLE_SERVER_NAME ? i18next.t("peopleProfiles:people") : title;
}

/** People's name now, of the workspace on screen, where no hook reads it. */
export function peopleDatabaseNameNow() {
  return shownName(names.get(lastWorkspace), i18next.t("peopleProfiles:people"));
}
