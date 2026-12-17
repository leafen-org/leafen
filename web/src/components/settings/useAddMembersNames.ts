import { useEffect, useState } from "react";
import { api } from "@/api";
import { usePeopleSearch } from "@/components/people/PeopleSearchFailed";
import type { Session } from "@/types";
import { workspaceMembershipBounds, type WorkspaceGuestDirectoryItem, type WorkspaceMemberCandidate } from "@/workspaceMembershipWire.generated";

/**
 * Whom "멤버 추가" finds by name beside the people already here: the
 * workspace's guests, every one of them — the list is read a window at a
 * time to its end, each window offered as it comes — and those on this
 * server the owner may add, the organization's and those they share another
 * workspace with (workspace_member_candidates.go), by what is `typed`. A read
 * of either that failed is said where their names would be, not read as no
 * one found; a member asking the owner instead (`request`) finds no one.
 */
export function useAddMembersNames({ session, workspaceId, request, typed }: {
  session: Session; workspaceId: string; request: boolean; typed: string;
}) {
  const [guests, setGuests] = useState<WorkspaceGuestDirectoryItem[]>([]);
  const [candidates, setCandidates] = useState<WorkspaceMemberCandidate[]>([]);
  const guestList = usePeopleSearch("guests"), byName = usePeopleSearch(typed);

  useEffect(() => {
    if (request) return undefined;
    const controller = new AbortController();
    void (async () => {
      let read: WorkspaceGuestDirectoryItem[] = [];
      let cursor = "";
      do {
        const directory = await api.listWorkspaceGuests(session, workspaceId, cursor, controller.signal);
        if (controller.signal.aborted) return;
        read = [...read, ...directory.guests];
        setGuests(read);
        cursor = directory.nextCursor ?? "";
      } while (cursor);
      guestList.settled(false);
    })().catch(() => { if (!controller.signal.aborted) guestList.settled(true); });
    return () => controller.abort();
  }, [guestList.settled, guestList.turn, request, session, workspaceId]);

  useEffect(() => {
    setCandidates([]);
    if (request || !typed || typed.includes("@") || Array.from(typed).length > workspaceMembershipBounds.memberCandidateQueryRunes) return undefined;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      api.listWorkspaceMemberCandidates(session, workspaceId, typed, controller.signal)
        .then((found) => { setCandidates(found.candidates); byName.settled(false); },
          () => { if (!controller.signal.aborted) byName.settled(true); });
    }, 200);
    return () => { window.clearTimeout(timer); controller.abort(); };
  }, [byName.settled, byName.turn, request, session, typed, workspaceId]);

  return {
    guests, candidates,
    search: {
      failed: guestList.failed || byName.failed,
      retry: () => { if (guestList.failed) guestList.retry(); if (byName.failed) byName.retry(); },
    },
  };
}
