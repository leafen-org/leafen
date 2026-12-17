import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { useClosedForLink } from "@/lib/productWindows";
import type { Session, Workspace } from "@/types";
import { invitationsMailFollow, useInvitationToast } from "./useInvitationToast";
import { useWorkspacePeople } from "./useWorkspacePeople";
import { useWholeWorkspaceInvitations } from "./useWorkspaceInvitations";
import { useWholeWorkspaceMembers } from "./useWholeWorkspaceMembers";
import { WorkspaceAddMembersDialog, type WorkspaceAddMembersResult } from "./WorkspaceAddMembersDialog";
import { addWorkspaceMembers } from "./workspaceMemberAdds";

const keepWorkspaces = async () => {};

/** "멤버 초대" from the workspace menu: the "멤버 추가하기" window opens
 * alone over the page, not over the settings window. What
 *  happened shows as a toast whose "사람" opens who was added or is waiting.
 *  Where this person cannot add or ask, 사람 opens with the reason instead. */
export function WorkspaceInviteDialog({ onClose, onOpenPeople, session, workspace }: {
  onClose(): void;
  onOpenPeople(): void;
  session: Session;
  workspace: Workspace;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const invitationToast = useInvitationToast();
  // A link going to a place here closes it, as the settings window (closeWindowsForLink).
  useClosedForLink(onClose);
  const people = useWorkspacePeople({ onWorkspaceRefresh: keepWorkspaces, session, workspace });
  const snapshot = people.snapshot;
  // Those already here, which it doesn't offer again: all of them, read whole past the first window.
  const everyone = useWholeWorkspaceMembers({ session, workspaceId: workspace.id, snapshot, wanted: true });
  const { invitations } = useWholeWorkspaceInvitations({ session, workspaceId: workspace.id, snapshot, wanted: true });
  // The window opens at once: the people here and the policy
  // come as the list is read, sending waits for them (a busy server held the
  // window back with no sign for as long as its read was retried).
  const canManage = snapshot ? snapshot.currentMember.role === "owner" : workspace.role !== "member";
  const addsOff = snapshot ? snapshot.memberAddPolicy === "disabled" || (!canManage && snapshot.memberRequests !== true) : false;
  const failed = !snapshot && !people.loading && Boolean(people.readFailed);
  useEffect(() => {
    if (addsOff || failed) onOpenPeople();
  }, [addsOff, failed, onOpenPeople]);
  if (addsOff || failed) return null;

  async function addMembers(emails: string[], message: string, picked: readonly { userId: string }[] = [], restricted = false): Promise<WorkspaceAddMembersResult> {
    const result = await addWorkspaceMembers(people.addMembers, t, emails, message, picked, restricted);
    // A line to read, with the next step: the invitation's link to hand on
    // where no mail carries it, as its pending row's "링크 복사" copies it;
    // else the way to who was added or is waiting. A mail the server then
    // couldn't send turns it into the failure, as the invitation's row says.
    invitationToast(result.notice, result.signupToken, onOpenPeople,
      invitationsMailFollow(session, workspace.id, result.follow?.mailed ?? [], result.follow?.mailFailedText ?? ""));
    return { added: result.added, error: result.error };
  }

  return (
    <WorkspaceAddMembersDialog session={session} workspace={workspace} request={!canManage}
      members={(everyone ?? snapshot?.members ?? []).filter((member) => !member.app)} invitations={invitations}
      busy={people.busyActions.has("addMember")} loading={!snapshot}
      onAdd={addMembers} onClose={onClose} />
  );
}
