import type { Workspace } from "@/types";

/**
 * The workspaces the person is only a guest of, one waiting to be a member
 * included, as the start-up read says. The windows that link or relate to a
 * database offer one to members alone, so a guest's ask for none
 * (databaseContainersApi) and show no sources, though the server would list
 * those shared with them, as it does to an app of theirs.
 */
let guestOf: ReadonlySet<string> = new Set();

export function noteGuestWorkspaces(workspaces: readonly Pick<Workspace, "id" | "guest">[] = []) {
  guestOf = new Set(workspaces.filter(({ guest }) => guest).map(({ id }) => id));
}

export function guestWorkspace(workspaceId: string) {
  return guestOf.has(workspaceId);
}
