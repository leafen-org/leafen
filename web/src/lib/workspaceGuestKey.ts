import type { WorkspaceGuestDirectoryItem } from "@/workspaceMembershipWire.generated";

/**
 * A workspace's guest as the server names them: their account, or "email:"
 * and the address a page was shared with where they have no account yet —
 * one name for each guest, which lists key their rows by (several invited by
 * address alone share an empty account).
 */
export function workspaceGuestKey(guest: Pick<WorkspaceGuestDirectoryItem, "userId" | "email">): string {
  return guest.userId || `email:${guest.email.trim().toLowerCase()}`;
}
