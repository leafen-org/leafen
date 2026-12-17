import { useCallback, useMemo } from "react";

import { readOrganizationSettingsGroupMembers } from "@/organizationSettingsApi";
import { organizationBounds, type OrganizationSettingsGroup, type OrganizationSettingsGroupMember } from "@/organizationWire.generated";
import type { Session } from "@/types";
import { groupMembersReaderFirst } from "./groupMemberOrder";
import { useReadWindows } from "./useReadWindows";

const memberId = (member: OrganizationSettingsGroupMember) => member.id;

/**
 * A settings group's members as its window lists them. The settings carry
 * each group's first window (the reader first, then in the order they went
 * in), which is all of most groups; the rest and a search are read a window
 * at a time (useReadWindows), so a group of thousands opens as fast as one
 * of ten. While a search waits for the server those in hand that it finds
 * show, which are only some of the group's (`searching`).
 */
export function useOrganizationGroupMembers({ session, organizationId, group, revision, userId, query }: {
  session: Session;
  organizationId: string;
  group: OrganizationSettingsGroup;
  /** The settings revision the group was read at. */
  revision: number;
  userId: string;
  query: string;
}) {
  const wanted = query.trim().toLowerCase();
  const arrange = useCallback((members: OrganizationSettingsGroupMember[]) => groupMembersReaderFirst(members, userId)
    .filter((member) => !wanted || `${member.displayName} ${member.email}`.toLowerCase().includes(wanted)), [userId, wanted]);
  const read = useCallback((cursor: string, limit: number | undefined, signal: AbortSignal) =>
    readOrganizationSettingsGroupMembers(session, organizationId, group.id, { cursor, query: wanted, limit }, signal)
      .then((page) => ({ items: page.members, next: page.nextCursor })), [group.id, organizationId, session, wanted]);
  // The group as the settings read it: its first window, its count and the revision.
  const readAt = JSON.stringify([group.id, revision, group.memberCount, group.membersNextCursor, group.members.map(memberId)]);
  const { change, ...list } = useReadWindows({
    key: wanted, firstKey: "", first: group.members, firstNext: group.membersNextCursor, readAt,
    typed: wanted !== "", most: organizationBounds.settingsMembersReadMost, idOf: memberId, arrange, read,
  });
  const { pending, read: inHand } = list;
  return {
    ...list,
    /** The members to list now; kept between renders, as a long list's window draws again as it scrolls. */
    shown: useMemo(() => pending ? arrange(inHand) : list.shown, [arrange, inHand, list.shown, pending]),
    /** The words are asked of the server, not answered yet: what is shown is only those in hand they find. */
    searching: pending,
    /** Takes members just removed from the group out at once, before it is read again. */
    removed: useCallback((memberIds: readonly string[]) =>
      change((members) => members.filter((member) => !memberIds.includes(member.organizationMemberId))), [change]),
  };
}
