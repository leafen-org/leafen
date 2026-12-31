import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SelfMark } from "@/components/people/SelfMark";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ArrowDown, ArrowUp, Search } from "@/icons/leafen";
import { confirmAction } from "@/components/ConfirmActionDialog";
import type { TeamspaceMember, TeamspaceMemberRole, TeamspacePageRole } from "@/teamspaceWire.generated";
import { TeamspaceInviteDialog } from "./TeamspaceInviteDialog";
import { TeamspaceRoleMenu } from "./TeamspaceRoleMenu";
import { requestAccountHistory } from "@/lib/accountHistory";
import { teamspaceOwnerDropQuestion, teamspaceRemoveMemberQuestion } from "./teamspaceLeaveQuestion";
import { teamspacePageRoleQuestion } from "./TeamspaceMemberPageRoleMenu";
import { teamspacePrivilegedQuestion } from "./teamspacePrivilegedQuestion";
import type { TeamspaceDialogController } from "./useTeamspaceDialog";
import styles from "./TeamspaceMembers.module.css";
import { ReadFailed } from "@/components/ReadFailed";
import { nameInitial } from "@/lib/nameInitial";
import { ownWords } from "@/lib/textDirection";

/**
 * A teamspace's members, its "멤버" tab: a search, "멤버 추가" opening the
 * invite dialog, and a table of names and roles whose role menu also removes,
 * after asking. What would take your own place in it asks first: your
 * ownership given up, the owner's question (teamspaceOwnerDropQuestion);
 * yourself removed, leaving's (onLeave); someone else removed, the removal's
 * (teamspaceRemoveMemberQuestion). A workspace owner who doesn't manage it
 * may still choose "팀스페이스 소유자" on their own row, after the privileged
 * question, the owner role being open to them
 * (privilegedTeamspaceSelfMembership).
 */
export function TeamspaceMembersView({ controller, initialInvite = false, onLeave }: {
  controller: TeamspaceDialogController; initialInvite?: boolean;
  /** Leaving it, as its settings' "✓ 참여 중" leaves: asked, said and closed there. */
  onLeave?: () => void;
}) {
  const { t } = useTranslation("teamspaceDialog");
  const [query, setQuery] = useState("");
  const [inviting, setInviting] = useState(initialInvite);
  // Owners first; the header turns the order around.
  const [ownersFirst, setOwnersFirst] = useState(true);
  const { busy, canInviteSelected, canManageSelected, managementRead, memberCursor, members, readFailed, selected, workspaceAdmin } = controller;
  if (!selected) return null;
  // The members not read: what failed, with a way to read them again — no
  // empty table, and no "멤버 추가" whose people come from that read.
  if (!managementRead) {
    return (
      <section className={styles.members} data-teamspace-members>
        {readFailed ? <ReadFailed message={readFailed} onRetry={controller.readManagementAgain} /> : null}
        {inviting ? <TeamspaceInviteDialog controller={controller} onClose={() => setInviting(false)} /> : null}
      </section>
    );
  }
  // Roles and removals are its owners' — not a restricted owner's, who changes no one's place
  // (membersLocked, the server's decision).
  const changesMembers = canManageSelected && !selected.membersLocked;
  const ownerCount = members.filter((member) => member.role === "owner").length || selected.summary.ownerCount;
  // No one leaves a default teamspace, and a teamspace keeps an owner (the server's refusals): "제거"
  // and the last owner's "팀스페이스 멤버" stay dimmed, saying why beside them — on the only owner's
  // own row, in a default teamspace or another, that another owner is needed first. A restricted
  // member is in a default one by their row alone, and goes with it.
  const lastOwner = (member: TeamspaceMember) => member.role === "owner" && ownerCount < 2;
  const optionOf = (member: TeamspaceMember) => controller.named.find((item) => item.principalType === member.principalType
    && item.principalId === member.principalId);
  const removeLocked = (member: TeamspaceMember, you: boolean) => lastOwner(member) && you ? t("manageSection.leaveOnlyOwner")
    : selected.isDefault && !optionOf(member)?.restricted ? t("memberList.removeDefault") : lastOwner(member) ? t("error.lastOwner") : undefined;
  const demoteLocked = (member: TeamspaceMember, you: boolean) => !lastOwner(member) ? undefined
    : t(you ? "memberList.demoteOnlyOwner" : "error.lastOwner");
  const normalized = query.trim().toLocaleLowerCase();
  const rank = (member: TeamspaceMember) => (member.role === "owner") === ownersFirst ? 0 : 1;
  const shown = (normalized ? members.filter((member) => controller.memberLabel(member).toLocaleLowerCase().includes(normalized)) : members)
    .slice().sort((left, right) => rank(left) - rank(right)
      || controller.memberLabel(left).localeCompare(controller.memberLabel(right)));

  // Every role change goes through here; giving up your own ownership asks first.
  async function changeRole(member: TeamspaceMember, role: TeamspaceMemberRole, you: boolean) {
    if (you && role === "owner" && !canManageSelected) {
      if (await confirmAction(teamspacePrivilegedQuestion("owner"))) void controller.becomeOwner(controller.currentUserId, t("notice.memberUpdated"));
      return;
    }
    if (you && member.role === "owner" && role !== "owner" && !await confirmAction(teamspaceOwnerDropQuestion())) return;
    void controller.updateMember(member, role, t("notice.memberUpdated"));
  }

  // A member's own role on the teamspace's pages, after its question; the members' own gives them that again.
  async function changePageRole(member: TeamspaceMember, role: TeamspacePageRole) {
    if (!selected || !await confirmAction(teamspacePageRoleQuestion(controller.memberLabel(member)))) return;
    void controller.updateMember(member, "member", t("notice.memberUpdated"), role === selected.memberPageRole ? undefined : role);
  }

  async function remove(member: TeamspaceMember, you: boolean) {
    if (!selected) return;
    // Removing yourself is leaving it: its question, notice and close.
    if (you && onLeave) { onLeave(); return; }
    if (await confirmAction(teamspaceRemoveMemberQuestion(controller.memberLabel(member), selected.name))) {
      void controller.removeMember(member, t("notice.memberRemoved"));
    }
  }

  return (
    <section className={styles.members} data-teamspace-members>
      <div className={styles.membersHead}>
        <label className={styles.search}>
          <Search size="small" aria-hidden="true" />
          <input value={query} placeholder={t("memberList.search")} aria-label={t("memberList.search")} onChange={(event) => setQuery(event.target.value)} />
        </label>
        {canInviteSelected ? <button type="button" className={styles.addButton} disabled={busy} onClick={() => setInviting(true)} data-teamspace-add-members>
          {t("memberList.add")}
        </button> : null}
      </div>
      {/* A search that finds no one keeps only the table's top rule and says so under it, its
          "이름 / 역할" head gone. */}
      <div className={styles.table} role="table" aria-label={t("members")}>
        {shown.length ? <div className={styles.headRow} role="row">
          <span role="columnheader">{t("memberList.name")}</span>
          <span role="columnheader" aria-sort={ownersFirst ? "descending" : "ascending"}>
            <button type="button" className={styles.sortButton} onClick={() => setOwnersFirst((current) => !current)}>
              {ownersFirst ? <ArrowDown size="tiny" aria-hidden="true" /> : <ArrowUp size="tiny" aria-hidden="true" />}
              {t("memberList.role")}
            </button>
          </span>
        </div> : null}
        {shown.map((member) => {
          const label = controller.memberLabel(member);
          const you = member.principalType === "user" && member.principalId === controller.currentUserId;
          // The name, "(나)", the workspace owner's or a restricted member's badge, the email under it.
          const option = optionOf(member);
          return (
            <div key={member.id} className={styles.row} role="row" data-teamspace-member={member.principalId}>
              <span className={styles.person} role="cell">
                {member.principalType === "user"
                  ? <PersonAvatar className={styles.avatar} userId={member.principalId} name={label} size={32} />
                  : <span className={styles.avatar} aria-hidden="true">{nameInitial(label)}</span>}
                <span className={styles.personText}>
                  <span className={styles.personName}>
                    <span className={styles.personLabel} {...ownWords()}>
                      <span>{label}</span>
                      {you ? <>{" "}<SelfMark className={styles.youMark} text={t("memberList.youMark")} /></> : null}
                    </span>
                    {option?.workspaceOwner ? <span className={styles.roleBadge}>{t("memberList.workspaceOwner")}</span> : null}
                    {option?.restricted ? <span className={styles.restrictedBadge}>{t("memberList.restricted")}</span> : null}
                  </span>
                  {option?.email ? <span className={styles.email} {...ownWords("ltr")}>{option.email}</span> : null}
                </span>
              </span>
              <span role="cell">
                {/* A member who may invite removes members only; roles are the owners', and a workspace owner's own. */}
                {changesMembers || (canInviteSelected || you && workspaceAdmin) && member.role !== "owner" ? (
                  <TeamspaceRoleMenu value={member.role} disabled={busy} label={t("memberList.roleMenu", { name: label })} rolesLocked={!changesMembers}
                    openRole={you && workspaceAdmin && member.principalType === "user" ? "owner" : undefined}
                    onChange={(role) => void changeRole(member, role, you)}
                    onRemove={() => void remove(member, you)} removeLocked={removeLocked(member, you)}
                    demoteLocked={demoteLocked(member, you)}
                    pageRole={changesMembers && member.role === "member" ? { own: member.pageRole ?? "", floor: selected.memberPageRole,
                      onChoose: (role) => void changePageRole(member, role) } : undefined}
                    onHistory={canManageSelected && member.principalType === "user" && !you && controller.organizationId
                      ? () => requestAccountHistory({ organizationId: controller.organizationId, userId: member.principalId, name: label }) : undefined} />
                ) : <span className={styles.roleFixed}>{t(member.role === "owner" ? "memberList.ownerRole" : "memberList.memberRole")}</span>}
              </span>
            </div>
          );
        })}
        {normalized && !shown.length ? <p className={styles.noMatch} role="status">{t("memberList.noMatch")}</p> : null}
      </div>
      {/* A further window that failed, read again from where it failed. */}
      {readFailed ? <ReadFailed message={readFailed} onRetry={() => void controller.loadMore("members")} />
        : memberCursor ? <button type="button" className={styles.more} disabled={busy} onClick={() => void controller.loadMore("members")}>{t("loadMore")}</button> : null}
      {inviting ? <TeamspaceInviteDialog controller={controller} onClose={() => setInviting(false)} /> : null}
    </section>
  );
}
