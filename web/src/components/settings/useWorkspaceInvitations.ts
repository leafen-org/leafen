import { useCallback, useEffect, useState } from "react";

import {
  listAllWorkspaceInvitations, readWorkspaceInvitationWindow, type WorkspaceMemberDirectorySnapshot,
} from "@/lib/workspaceMemberDirectoryTransport";
import type { Session } from "@/types";
import { workspaceMembershipBounds, type WorkspaceMemberInvitation } from "@/workspaceMembershipWire.generated";
import { useReadWindows } from "./useReadWindows";

const NO_INVITATIONS: WorkspaceMemberInvitation[] = [];
const invitationId = (invitation: WorkspaceMemberInvitation) => invitation.id;

/**
 * The waiting invitations as 설정 › 사람's table lists them after the members,
 * oldest first: the people read brings their first window, all of them in
 * most workspaces, and the rest — a company invited at once — are read a
 * window at a time (useReadWindows). Words being searched look at them all.
 */
export function useWorkspaceInvitationWindows({ session, workspaceId, snapshot, query }: {
  session: Session;
  workspaceId: string;
  snapshot: WorkspaceMemberDirectorySnapshot | null;
  query: string;
}) {
  const wanted = query.trim().toLowerCase();
  const arrange = useCallback((invitations: WorkspaceMemberInvitation[]) =>
    wanted ? invitations.filter((invitation) => invitation.email.includes(wanted)) : invitations, [wanted]);
  const read = useCallback(async (cursor: string, limit: number | undefined, signal: AbortSignal) => {
    if (wanted) return { items: arrange(await listAllWorkspaceInvitations(session, workspaceId, signal)), next: null };
    return readWorkspaceInvitationWindow(session, workspaceId, cursor, signal, limit);
  }, [arrange, session, wanted, workspaceId]);
  return useReadWindows({
    key: wanted, firstKey: "", first: snapshot?.invitations ?? NO_INVITATIONS, firstNext: snapshot?.invitationsNext ?? null, readAt: snapshot,
    typed: wanted !== "", most: workspaceMembershipBounds.memberInvitations, idOf: invitationId, arrange, read,
  });
}

/**
 * Every waiting invitation, for what asks about one address: the add window's
 * "already here" and what became of those just added. The people read's own
 * list when it holds them all, else read whole once something asks
 * (`wanted`), and again as the people are read again: until it is in, or when
 * it can't be read, the list before it or the first window stands for it
 * (`reading`), where an address may be missing.
 */
export function useWholeWorkspaceInvitations({ session, workspaceId, snapshot, wanted }: {
  session: Session;
  workspaceId: string;
  snapshot: WorkspaceMemberDirectorySnapshot | null;
  wanted: boolean;
}): { invitations: readonly WorkspaceMemberInvitation[]; reading: boolean } {
  const [whole, setWhole] = useState<{ place: string; readAt: unknown; invitations: WorkspaceMemberInvitation[] } | null>(null);
  const place = `${session.user.id}\u0000${workspaceId}`;
  const needed = wanted && Boolean(snapshot?.invitationsNext);
  useEffect(() => {
    if (!needed) return undefined;
    const controller = new AbortController();
    listAllWorkspaceInvitations(session, workspaceId, controller.signal).then((invitations) => {
      if (!controller.signal.aborted) setWhole({ place, readAt: snapshot, invitations });
    }, () => undefined);
    return () => controller.abort();
  }, [needed, place, session, snapshot, workspaceId]);
  return {
    invitations: needed && whole?.place === place ? whole.invitations : snapshot?.invitations ?? NO_INVITATIONS,
    reading: needed && !(whole?.place === place && whole.readAt === snapshot),
  };
}
