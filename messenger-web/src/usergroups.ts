// The workspace's user groups (@design-team), as Slack's usergroups.list
// writes them: read once the workspace is and as the line comes back, and
// one at a time as the live line says they changed (subteam_created,
// subteam_updated). Kept outside any component: a message's words, the box
// and the directory all read them.
import { useSyncExternalStore } from "react";

import { callMethod, list } from "./api";
import { listen } from "./liveBus";
import type { SubteamEvent, Usergroup as UsergroupRecord } from "./usergroupsWire.generated";

/** A group, with what the screens read of it (contracts/messenger-usergroups-wire.json). */
export type Usergroup = Pick<UsergroupRecord, "id" | "name" | "handle"> & Partial<UsergroupRecord>;

let groups: Record<string, Usergroup> = {};
const listeners = new Set<() => void>();

function put(next: Record<string, Usergroup>) {
  groups = next;
  for (const listener of listeners) listener();
}

export async function loadUsergroups() {
  const answer = await callMethod("usergroups.list", { include_users: "true", include_disabled: "true" });
  const read = list(answer, "usergroups");
  if (read) put(Object.fromEntries(read.map((group) => [group.id, group])));
}

/** A group a call answered with, kept without waiting for the live line. */
export function keepUsergroup(group: Usergroup) {
  put({ ...groups, [group.id]: group });
}

listen((event) => {
  if ((event.type === "subteam_created" || event.type === "subteam_updated") && event.subteam) keepUsergroup((event as unknown as SubteamEvent).subteam);
  else if (event.type === "hello") void loadUsergroups();
});

/** Every group by ID, the disabled too. */
export function useUsergroups(): Record<string, Usergroup> {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    () => groups,
  );
}

/** The groups one may call on now, by name. */
export function enabledGroups(): Usergroup[] {
  return Object.values(groups)
    .filter((group) => !group.date_delete)
    .sort((a, b) => a.name.localeCompare(b.name));
}

/** What a group is called in a message: its handle, or the one the message kept. */
export function handleOf(id: string, kept?: string): string {
  return groups[id]?.handle ?? kept?.replace(/^@/, "") ?? id;
}

/** Whether a person is in a group one may call on. */
export function inGroup(id: string, user: string): boolean {
  const group = groups[id];
  return Boolean(group && !group.date_delete && group.users?.includes(user));
}
