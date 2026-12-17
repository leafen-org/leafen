import { useEffect, useState } from "react";
import { api } from "@/api";
import type { Session } from "@/types";
import {
  workspaceMembershipBounds,
  type WorkspaceMemberDirectoryItem,
  type WorkspaceMemberMembershipsResponse,
} from "@/workspaceMembershipWire.generated";

export type WorkspaceMemberMembershipKind = "teamspaces" | "groups";

/** Whether the member directory gave only the first few of a person's teamspaces or groups. */
export function membershipsCutShort(member: WorkspaceMemberDirectoryItem, kind: WorkspaceMemberMembershipKind) {
  return kind === "teamspaces"
    ? (member.teamspaceCount ?? 0) > (member.teamspaces?.length ?? 0)
    : (member.groupCount ?? 0) > (member.groups?.length ?? 0);
}

function validWhole(response: WorkspaceMemberMembershipsResponse, userId: string) {
  const entries = (count: unknown, list: unknown) => Number.isSafeInteger(count) && (count as number) >= 0
    && Array.isArray(list) && list.length <= Math.min(count as number, workspaceMembershipBounds.memberMembershipsListed)
    && list.every((entry) => typeof entry?.id === "string" && typeof entry.name === "string"
      && (entry.memberCount === undefined || (Number.isSafeInteger(entry.memberCount) && entry.memberCount >= 0)));
  return response?.userId === userId && entries(response.teamspaceCount, response.teamspaces)
    && entries(response.groupCount, response.groups);
}

/**
 * A person's whole list of teamspaces and groups for their menu in the member
 * table, read once the menu opens on a list the directory gave only the first
 * few of: the menu then lists every one and its filter finds every teamspace
 * they are in. Null until it comes, where the directory's list is already
 * whole, or where it can't be read (the menu keeps the first few and how many
 * more there are).
 */
export function useWorkspaceMemberMemberships(
  session: Session, workspaceId: string, member: WorkspaceMemberDirectoryItem | undefined,
  kind: WorkspaceMemberMembershipKind | undefined,
) {
  const [whole, setWhole] = useState<WorkspaceMemberMembershipsResponse | null>(null);
  const userId = member?.userId;
  const cutShort = Boolean(member && kind && membershipsCutShort(member, kind));
  useEffect(() => {
    if (!userId || !cutShort) return;
    const controller = new AbortController();
    api.readWorkspaceMemberMemberships(session, workspaceId, userId, controller.signal).then((response) => {
      if (!controller.signal.aborted && validWhole(response, userId)) setWhole(response);
    }, () => undefined);
    return () => controller.abort();
  }, [session, workspaceId, userId, cutShort]);
  return whole && whole.userId === userId ? whole : null;
}
