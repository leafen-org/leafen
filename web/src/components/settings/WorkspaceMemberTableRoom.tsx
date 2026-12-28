import type { useTranslation } from "react-i18next";
import type { WorkspaceMemberDirectoryItem } from "@/workspaceMembershipWire.generated";
import { workspaceMemberRoleName, type WorkspaceMemberRole } from "./WorkspaceMemberRoleMenu";
import styles from "./WorkspaceMemberTable.module.css";

type Translate = ReturnType<typeof useTranslation<"workspaceSettingsDialog">>["t"];
type RoomWord = { text: string; after?: "chevron" | "actions" };

/** The words of a row's count of teamspaces or groups: none reads "사용 권한 없음" for teamspaces and "없음" for groups. */
export function memberCountWords(t: Translate, kind: "teamspaces" | "groups", count: number) {
  if (count === 0) return t(kind === "teamspaces" ? "memberTeamspaceNoAccess" : "memberMembershipNone");
  return t(kind === "teamspaces" ? "memberTeamspaceCount" : "memberGroupCount", { count });
}

/**
 * The room the members table's columns need, in every word the list's rows
 * say and nothing drawn: the columns are as wide as their words at least
 * (.members), and a long list draws only the rows near the window, so without
 * it they would shift sideways as wider words scroll in and out.
 */
export function WorkspaceMemberTableRoom({ t, members, invitations, roleOf }: {
  t: Translate;
  members: readonly WorkspaceMemberDirectoryItem[];
  invitations: readonly { restricted?: boolean }[];
  roleOf(member: WorkspaceMemberDirectoryItem): WorkspaceMemberRole;
}) {
  const teamspaces = new Set<number>(), groups = new Set<number>(), roles = new Set<WorkspaceMemberRole>();
  for (const member of members) {
    roles.add(roleOf(member));
    if (member.app) continue;
    teamspaces.add(member.teamspaceCount ?? 0);
    groups.add(member.groupCount ?? 0);
  }
  const invited = new Set<WorkspaceMemberRole>(invitations.map((invitation) => invitation.restricted ? "restricted" : "member"));
  const counts = (kind: "teamspaces" | "groups", values: Set<number>): RoomWord[] =>
    [...values].map((count) => ({ text: memberCountWords(t, kind, count), after: count ? "chevron" : undefined }));
  const columns: RoomWord[][] = [
    counts("teamspaces", teamspaces), counts("groups", groups),
    [...[...roles].map((role): RoomWord => ({ text: workspaceMemberRoleName(t, role), after: "chevron" })),
      ...[...invited].map((role): RoomWord => ({ text: workspaceMemberRoleName(t, role), after: "actions" }))],
  ];
  return (
    <div className={styles.room} aria-hidden="true">
      {columns.map((words, column) => (
        <span key={column}>
          {words.map((word) => <span key={`${word.text}:${word.after ?? ""}`} data-word={word.text} data-after={word.after} />)}
        </span>
      ))}
    </div>
  );
}
