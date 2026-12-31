import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { inviteMailTime } from "@/lib/inviteMail";
import { personDistinction } from "@/lib/peopleDirectory";
import { LinePieces } from "@/components/LinePieces";
import { ownWords } from "@/lib/textDirection";
import type { WorkspaceMemberDirectoryItem, WorkspaceMemberInvitation } from "@/workspaceMembershipWire.generated";
import type { WorkspaceMemberRole } from "./WorkspaceMemberRoleMenu";
import styles from "./WorkspaceMemberPhoneList.module.css";
import { SelfMark } from "@/components/people/SelfMark";

/**
 * A phone's members: no
 * table, a line for each person — their 28px face 10px in, their name in
 * 16px with "(나)" on one's own and a restricted member's tag, their address
 * in 14px under it, and at the line's end their role, opening its choices
 * where it can be changed (the role menu's phone screen,
 * WorkspaceMemberRoleMenu) — an owner's, said there, is no tag as well.
 * Teamspaces and groups stay with the computer's table. An invitation waits
 * on a line of its own with its link to copy and its cancel.
 */
export function WorkspaceMemberPhoneList({ members, invitations, label, roleOf, roleControl, currentUserId, busyActions, onCopyInvitation, onCancelInvitation }: {
  members: readonly WorkspaceMemberDirectoryItem[];
  invitations: readonly WorkspaceMemberInvitation[];
  label(member: WorkspaceMemberDirectoryItem): string;
  roleOf(member: WorkspaceMemberDirectoryItem): WorkspaceMemberRole;
  roleControl(member: WorkspaceMemberDirectoryItem): ReactNode;
  currentUserId: string;
  busyActions: ReadonlySet<string>;
  onCopyInvitation(token: string): void;
  onCancelInvitation(invitationId: string): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <div className={styles.list} role="list" aria-label={t("peopleTabMembers")} data-member-phone-list>
      {members.map((member) => {
        const name = label(member), role = roleOf(member);
        const own = member.userId === currentUserId;
        return (
          <div key={member.id} role="listitem" className={styles.row} data-workspace-member={member.userId} data-muted={member.suspended ? "true" : undefined}>
            <PersonAvatar className={styles.avatar} userId={member.userId} name={name} size={28} suspended={member.suspended} />
            <span className={styles.text}>
              <span className={styles.nameLine}>
                {/* One's own "(나)" ends the name and is cut with it, the tag kept whole after them or under them. */}
                <strong className={styles.name} {...ownWords()}>{name}{own ? <SelfMark className={styles.me} text={t("memberPhoneMe")} /> : null}</strong>
                {role === "restricted" ? <span className={styles.restrictedTag} data-role={role}>{t("memberPhoneRestrictedTag")}</span> : null}
              </span>
              <span className={styles.sub}><LinePieces pieces={[member.suspended ? t("managedUsersSuspended") : "", member.app ? t("appAccountMember") : member.email || personDistinction(member.userId)]} /></span>
            </span>
            <span className={styles.role}>{roleControl(member)}</span>
          </div>
        );
      })}
      {invitations.map((invitation) => (
        <div key={invitation.id} role="listitem" className={styles.row} data-invitation="true">
          <PersonAvatar className={styles.avatar} name={invitation.email} size={28} />
          <span className={styles.text}>
            <span className={styles.nameLine}><strong className={styles.name} {...ownWords("ltr")}>{invitation.email}</strong>
              {/* An invitation as a restricted member carries a member's tag of it. */}
              {invitation.restricted ? <span className={styles.restrictedTag} data-role="restricted">{t("memberPhoneRestrictedTag")}</span> : null}</span>
            {invitation.mailFailed ? <span className={`${styles.failed} ${styles.waits}`} data-invitation-mail-failed>{t("invitationMailFailed")}</span>
              : <span className={`${styles.sub} ${styles.waits}`}>{invitation.mailWaitsUntil
                ? t("invitationMailLater", { ...inviteMailTime(invitation.mailWaitsUntil) }) : t("invitationPending")}</span>}
          </span>
          <span className={styles.role}>
            {invitation.signupToken ? (
              <button type="button" className={styles.action} data-invitation-copy onClick={() => onCopyInvitation(invitation.signupToken ?? "")}>
                {t("inviteLinkCopy")}
              </button>
            ) : null}
            <button type="button" className={styles.action} disabled={busyActions.has(`cancel:${invitation.id}`)}
              onClick={() => onCancelInvitation(invitation.id)}>
              {t("cancelInvitation")}
            </button>
          </span>
        </div>
      ))}
    </div>
  );
}
