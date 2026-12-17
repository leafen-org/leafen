import { useCallback, useMemo } from "react";

import {
  readWorkspaceMemberWindow,
  type WorkspaceMemberDirectorySnapshot,
  type WorkspaceMemberOrder,
} from "@/lib/workspaceMemberDirectoryTransport";
import type { Session } from "@/types";
import { workspaceMembershipBounds, type WorkspaceMemberDirectoryItem } from "@/workspaceMembershipWire.generated";
import { useReadWindows } from "./useReadWindows";
import { sortWorkspaceMembers, type WorkspaceMemberSort } from "./workspaceMemberTableModel";

const NO_MEMBERS: WorkspaceMemberDirectoryItem[] = [];
const memberId = (member: WorkspaceMemberDirectoryItem) => member.userId;

/**
 * The workspace's members as 설정 › 사람's table lists them. The people read
 * brings their first window, by name in the reader's language, which is all
 * of them in most workspaces; the rest, another order and a search are read
 * a window at a time (useReadWindows).
 */
export function useWorkspaceMemberWindows({ session, workspaceId, snapshot, sort, query, locale, label, matches, rolesNamed }: {
  session: Session;
  workspaceId: string;
  snapshot: WorkspaceMemberDirectorySnapshot | null;
  sort: WorkspaceMemberSort;
  query: string;
  locale: string;
  /** How the table names a member, which it orders by. */
  label: (member: WorkspaceMemberDirectoryItem) => string;
  /** Whether a member answers the words, when every member is in hand. */
  matches: (member: WorkspaceMemberDirectoryItem, words: string) => boolean;
  /** The roles whose name holds the words, for the server to find their people too. */
  rolesNamed: (words: string) => WorkspaceMemberOrder["roles"];
}) {
  const wanted = query.trim().toLowerCase();
  const order = useMemo<WorkspaceMemberOrder>(() => ({
    sort: sort.key, descending: sort.descending, locale, query: wanted, roles: wanted ? rolesNamed(wanted) : undefined,
  }), [locale, rolesNamed, sort.descending, sort.key, wanted]);
  const arrange = useCallback((members: WorkspaceMemberDirectoryItem[]) =>
    sortWorkspaceMembers(wanted ? members.filter((member) => matches(member, wanted)) : members, sort, label, locale), [label, locale, matches, sort, wanted]);
  const read = useCallback((cursor: string, limit: number | undefined, signal: AbortSignal) =>
    readWorkspaceMemberWindow(session, workspaceId, order, cursor, signal, limit).then((page) => ({ items: page.members, next: page.nextCursor })),
  [order, session, workspaceId]);
  return useReadWindows({
    key: JSON.stringify([sort.key, sort.descending, wanted, locale]), firstKey: JSON.stringify(["user", false, "", snapshot?.locale ?? locale]),
    first: snapshot?.members ?? NO_MEMBERS, firstNext: snapshot?.membersNext ?? null, readAt: snapshot,
    typed: wanted !== "", most: workspaceMembershipBounds.memberDirectoryMaximumPageSize, idOf: memberId, arrange, read,
  });
}
