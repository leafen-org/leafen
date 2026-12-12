import type { Dispatch, SetStateAction } from "react";
import type { TeamspaceMember, TeamspaceMutationInput, TeamspaceSnapshotResponse } from "@/teamspaceWire.generated";
import type { createNativeTeamspaceBrowser } from "@/lib/nativeTeamspaceBrowser";
import type { DialogTeamspace } from "./teamspaceDialogModel";

type MemberChange = Omit<TeamspaceMutationInput, "requestId">;

/** The writes that change who is in a teamspace, or with which role. */
export function teamspaceMemberAction(action: string): boolean {
  return action === "add_member" || action === "update_member" || action === "remove_member";
}

/**
 * A member added, changed or taken out from the teamspace window, as its
 * answer came: one taken out leaves the list, and one's own new role shows on
 * the teamspace at once. Who manages the teamspace — its owners who answer
 * for it, or the workspace's owner standing in where none does — then is read
 * again with the teamspaces (the window's snapshot), so the members' role
 * menus follow at once rather than at the workspace's next change check: a workspace owner
 * who just stopped owning it is no longer offered roles the server refuses
 * them. A refused change (`applied` false) only reads again, the teamspace
 * having changed meanwhile.
 */
export function followTeamspaceMemberChange(input: MemberChange, applied: boolean, {
  currentUserId, setMembers, setTeamspaces, browser, publishSnapshot,
}: {
  currentUserId: string;
  setMembers: Dispatch<SetStateAction<TeamspaceMember[]>>;
  setTeamspaces: Dispatch<SetStateAction<DialogTeamspace[]>>;
  browser: Pick<ReturnType<typeof createNativeTeamspaceBrowser>, "readSnapshot">;
  publishSnapshot(result: TeamspaceSnapshotResponse): void;
}) {
  if (!input.teamspaceId || !teamspaceMemberAction(input.action)) return;
  if (applied && input.action === "remove_member") {
    setMembers((current) => current.filter((member) => (
      member.principalType !== input.principalType || member.principalId !== input.principalId
    )));
  } else if (applied && input.principalType === "user" && input.principalId === currentUserId && input.memberRole) {
    const role = input.memberRole;
    setTeamspaces((current) => current.map((item) => item.id === input.teamspaceId ? {
      ...item, joined: true, membershipRole: role, role,
    } : item));
  }
  void browser.readSnapshot().then((result) => { if (result) publishSnapshot(result); }).catch(() => undefined);
}
