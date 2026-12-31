import { useState, type ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import { ChevronRight, ChevronUpDown, GroupPeopleIcon } from "@/icons/leafen";
import type { PublicMutationTeamspace } from "@/publicMutationWire.generated";
import { PAGE_SHARE_ROLES, sharePermissionLabel, TopBarSharePermissionPicker, type ShareRoleChoice } from "./TopBarSharePermissionPicker";
import { styles } from "./topBarStyles";
import access from "./TopBarShareAccess.module.css";
import inherited from "./TopBarShareInherited.module.css";
import { KeptIconGlyph } from "@/components/teamspace/KeptIconGlyph";
import { nameInitial } from "@/lib/nameInitial";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { SharePhoneGroupMark, SharePhoneGroupRow, SharePhonePerson, SharePhonePersonText } from "./TopBarSharePhone";
import { ShareRowTip, ShareRowTipPage } from "./ShareRowTip";
import { shareTeamspaceName } from "./topBarShareModel";
import { isClosedName } from "@/lib/closedMentions";

export type TeamspaceShareGroup = "owner" | "member";

/**
 * What the teamspace's closed row says of its owners' and members' roles on
 * the page: the one role when both groups hold it; else "mixed", or
 * "limited" when either group has none. It never names one group's role for
 * both, so the row can't tell members they hold the owners' full access
 * while the page refuses them what only full access may do (its
 * connections, its sharing).
 */
export function teamspaceOverviewRole(teamspace: Pick<PublicMutationTeamspace, "role" | "ownerRole">): ShareRoleChoice | "mixed" | "limited" {
  if (teamspace.ownerRole === teamspace.role) return teamspace.role;
  return teamspace.ownerRole === "none" || teamspace.role === "none" ? "limited" : "mixed";
}

/**
 * A teamspace page's teamspace in its share window: "〈팀스페이스〉의 멤버 · 팀스페이스 · N명의 사용자" with the
 * groups' role (teamspaceOverviewRole) and ⇕, which opens to "소유자 · 팀 소유자 N명" and "멤버 · 멤버
 * N명", each with its role's menu. It is the window's other groups' kind of
 * row (TopBarShareInherited):
 * under the pointer a chevron takes its mark's place, turned down while it
 * is open, and open it hides its role; pressed, it grounds faintly until the
 * pointer leaves it, its pressed look —
 * a pointer only passing over it grounds nothing; each group 16px in under it with
 * two people on a round tint. Changing one below the teamspace's top says
 * it overrides the pages above — a database row's page unlinks from its
 * database's. Nobody changes the group they are in.
 */
export function TopBarShareTeamspace({ teamspace, roles = PAGE_SHARE_ROLES, disabled, readOnly, linked, onChange }: {
  teamspace: PublicMutationTeamspace; disabled: boolean; readOnly: boolean;
  /** What the page gives, to which a group's menu adds no access. */
  roles?: ShareRoleChoice[];
  /** The page's sharing follows its teamspace's still (no unlink banner). */
  linked: boolean;
  onChange(group: TeamspaceShareGroup, role: ShareRoleChoice): void;
}) {
  const { t } = useTranslation("topBar");
  const { phone } = useSidebarLayout(true);
  const tips = useTeamspaceRowTips(teamspace, linked);
  const [open, setOpen] = useState(false), name = shareTeamspaceName(teamspace.name);
  const overview = teamspaceOverviewRole(teamspace);
  const groups: { group: TeamspaceShareGroup; label: string; count: string; role: ShareRoleChoice }[] = [
    { group: "owner", label: t("teamspaceOwners"), count: t("teamspaceOwnerCount", { count: teamspace.ownerCount }), role: teamspace.ownerRole },
    { group: "member", label: t("teamspaceMembersGroup"), count: t("teamspaceMemberCount", { count: teamspace.memberCount }), role: teamspace.role },
  ];
  const overviewLabel = overview === "mixed" ? t("teamspaceMixedAccess") : overview === "limited" ? t("teamspaceLimitedAccess") : sharePermissionLabel(overview, t);
  const mark = <KeptIconGlyph icon={teamspace.icon} fallback={nameInitial(name)} />;
  const picker = ({ group, role }: typeof groups[number], phoneRow?: ReactNode) => <TopBarSharePermissionPicker more={Boolean(phoneRow)} person={phoneRow}
    value={role} roles={[...roles, "none"]} readOnly={readOnly} disabled={disabled || teamspace.viewerGroup === group}
    note={teamspace.changeUnlinks ? t("teamspaceRoleNote") : undefined}
    onChange={next => { if (next !== role) onChange(group, next); }} />;
  // A phone's is a person's row, as those a page above gives have it, and so are the two groups it opens to.
  if (phone) return <>
    <SharePhoneGroupRow icon={mark} name={t("teamspaceMembers", { name })} count={t("inheritedPeople", { count: teamspace.memberCount })}
      role={overviewLabel} expanded={open} onPress={() => setOpen(current => !current)} data={{ "data-share-teamspace-row": "" }} />
    {open ? groups.map(entry => {
      const face = <SharePhoneGroupMark><GroupPeopleIcon pixels={20} weight="fill" /></SharePhoneGroupMark>;
      const text = <SharePhonePersonText name={entry.label} you={false} role={`${entry.count} · ${sharePermissionLabel(entry.role, t)}`} />;
      return <SharePhonePerson key={entry.group} face={face} data={{ "data-share-teamspace-group": entry.group }}>
        {text}{picker(entry, <>{face}{text}</>)}
      </SharePhonePerson>;
    }) : null}
  </>;
  return <>
    <button type="button" className={`${styles.shareRow} ${inherited.groupRow} ${inherited.teamspaceHead}`} aria-expanded={open}
      onClick={() => setOpen(current => !current)} data-share-tip-row data-share-teamspace-row
      onPointerDown={(event) => event.currentTarget.setAttribute("data-pressed", "")}
      onPointerLeave={(event) => event.currentTarget.removeAttribute("data-pressed")}>
      <span className={inherited.groupLead} aria-hidden="true">
        <ChevronRight size="regular" className={`${inherited.groupChevron} ${inherited.teamspaceChevron}`} />
        <span className={`${access.teamspaceIcon} ${inherited.teamspaceLeadIcon}`}>
          {mark}
        </span>
      </span>
      <ShareRowTip className={styles.shareText} text={tips.head}><span className={inherited.groupTitle}>{t("teamspaceMembers", { name })}</span>
        <span>{t("teamspacePeople", { count: teamspace.memberCount })}</span></ShareRowTip>
      {open ? null : <span className={`${styles.sharePermission} ${inherited.teamspaceRole}`}>
        {overviewLabel} <ChevronUpDown size="tiny" aria-hidden="true" />
      </span>}
    </button>
    {open ? groups.map(entry => <div key={entry.group} className={`${styles.shareRow} ${inherited.teamspaceGroup}`}
      data-share-tip-row data-share-teamspace-group={entry.group}>
      <span className={`${inherited.groupIcon} ${inherited.teamspaceGroupIcon}`} aria-hidden="true"><GroupPeopleIcon pixels={20} weight="fill" /></span>
      <ShareRowTip className={styles.shareText} text={tips[entry.group]}><span>{entry.label}</span><span>{entry.count}</span></ShareRowTip>
      {picker(entry)}
    </div>) : null}
  </>;
}

/**
 * What a teamspace page's rows say under the pointer: while the page
 * follows its teamspace, its row, each group's and everyone in the workspace
 * that their access comes from the teamspace and changing it restricts the
 * page; once it doesn't, the row names the teamspace's people, the owners'
 * group its owners and the members' group its owners and members alike.
 */
export function useTeamspaceRowTips(teamspace: Pick<PublicMutationTeamspace, "name" | "icon">, linked: boolean) {
  const { t } = useTranslation("topBar");
  const title = shareTeamspaceName(teamspace.name), values = { title };
  const page = <ShareRowTipPage icon={<KeptIconGlyph icon={teamspace.icon} fallback={nameInitial(title)} />} />;
  const inheritedTip = <Trans t={t} i18nKey="topBar:rowTipInherited" values={values} components={{ page }} />;
  if (linked) return { head: inheritedTip, owner: inheritedTip, member: inheritedTip, workspace: inheritedTip };
  return {
    // Called a teamspace alone, its people are its owners and members, not those of "〈a teamspace〉 teamspace".
    head: <Trans t={t} i18nKey={isClosedName(teamspace.name) ? "topBar:rowTipTeamspaceMembers" : "topBar:rowTipTeamspacePeople"} values={values} components={{ page }} />,
    owner: <Trans t={t} i18nKey="topBar:rowTipTeamspaceOwners" values={values} components={{ page }} />,
    member: <Trans t={t} i18nKey="topBar:rowTipTeamspaceMembers" values={values} components={{ page }} />,
    workspace: undefined,
  };
}
