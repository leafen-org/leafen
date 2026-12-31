import { isClosedName } from "@/lib/closedMentions";
import { Fragment, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Trans, useTranslation } from "react-i18next";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { ChevronRight, ChevronUpDown, DotsHorizontal, RestoreIcon, SlidersIcon, TableIcon, UnlinkSharingIcon } from "@/icons/leafen";
import { NativeActionMenu, NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type {
  PublicMutationInheritedGroup,
  PublicMutationInheritedPerson,
  PublicMutationRole,
  PublicMutationShareUnlink,
} from "@/publicMutationWire.generated";
import { sharePermissionLabel, TopBarSharePermissionPicker, type ShareRoleChoice } from "./TopBarSharePermissionPicker";
import { ShareRowTip, ShareRowTipPage } from "./ShareRowTip";
import { SharePersonMark } from "./SharePersonMark";
import { shareParentTitle, sharePrincipalNote, shareTeamspaceName } from "./topBarShareModel";
import { UnseenPageIcon } from "./PageNamed";
import { styles } from "./topBarStyles";
import inherited from "./TopBarShareInherited.module.css";
import access from "./TopBarShareAccess.module.css";
import { useMenuButtonTrigger } from "@/lib/menuButtonTrigger";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { SharePhoneGroupRow, SharePhonePerson, SharePhonePersonText, sharePhoneStyles as phoneCss } from "./TopBarSharePhone";
import { nameInitial } from "@/lib/nameInitial";
import { KeptIconGlyph } from "@/components/teamspace/KeptIconGlyph";
import { ownWords } from "@/lib/textDirection";

/** What the window may change of someone the page has from above it. */
export type SharedAboveChanges = {
  disabled: boolean; readOnly: boolean;
  /** A database's own window: what its page gives them is the page's to lower or take away, and more is given here, by a share of the database's own. */
  widensOnly?: boolean;
  /** What the teamspace's members have on the page: one of them is offered nothing under it. */
  teamspaceMemberRole?: PublicMutationRole | "none";
  /** What the page may give them instead (DATABASE_SHARE_ROLES on a full-page database); a page's roles otherwise. */
  roles?: ShareRoleChoice[];
  /** teamspace: the person is one of the teamspace's members with a role of their own (group.teamspace). */
  onChange(person: PublicMutationInheritedPerson, role: PublicMutationRole | null, teamspace?: boolean): void;
  /** Lets one of them make pages in the database, by a share of its own at the role they have; none on a page that is no database. */
  onPages?(person: PublicMutationInheritedPerson, makes: boolean): void;
};

/** What gives someone the page, as their row and menu name it: the page above, the one over a database for its items, or the teamspace. */
export function sharedAboveTitle(group: PublicMutationInheritedGroup, person: PublicMutationInheritedPerson) {
  if (person.fromTitle?.trim()) return shareParentTitle({ title: person.fromTitle }).trim();
  return group.teamspace ? shareTeamspaceName(group.pageTitle) : shareParentTitle({ title: group.pageTitle, database: group.database });
}

/** The role of someone the page has from above it, and its menu, which says what a change does: in their row, and as the invite field finds them. */
export function TopBarShareInheritedRole({ group, person, phoneRow, disabled, readOnly, widensOnly = false, teamspaceMemberRole, roles, onChange, onPages }:
  { group: PublicMutationInheritedGroup; person: PublicMutationInheritedPerson;
    /** On a phone their row, which heads the sheet its "⋯" opens. */
    phoneRow?: ReactNode } & SharedAboveChanges) {
  const { t } = useTranslation("topBar");
  return <TopBarSharePermissionPicker more={Boolean(phoneRow)} person={phoneRow} value={person.role} roles={roles} disabled={disabled} readOnly={readOnly} note={t("teamspaceRoleNote")}
    {...(widensOnly ? { minimumRole: person.role, removeDisabled: true }
      : group.teamspace && teamspaceMemberRole && teamspaceMemberRole !== "none"
        ? { minimumRole: teamspaceMemberRole, removeDisabled: true } : {})}
    current={<Trans t={t} i18nKey="topBar:pageAccessVia" values={{ title: sharedAboveTitle(group, person) }} components={{ b: <strong /> }} />}
    pages={onPages ? { makes: false, onChange: makes => onPages(person, makes) } : undefined}
    onChange={next => { if (next !== person.role && next !== "none") onChange(person, next, group.teamspace); }}
    onRemove={() => onChange(person, null, group.teamspace)} />;
}

/**
 * The people a page inherits from the pages above it: a row per page, "〈page〉에 초대된 사용자 ·
 * 사용자 N명 · 〈role〉", which opens to its people. A person's menu heads with
 * the role they have from that page; choosing another changes it here. A
 * database item's page has one row, named for its database with a table
 * icon, and each person's menu names the page above that gives their role.
 * One closed to the reader has the mark and words of a page out of their
 * sight in its place.
 */
export function TopBarShareInheritedGroups({
  groups, disabled, readOnly, widensOnly = false, pageIcon, teamspaceIcon = "", teamspaceMemberRole, roles, onChange, onPages, loadPeople,
}: SharedAboveChanges & {
  groups: readonly PublicMutationInheritedGroup[];
  /** The page's own icon. */
  pageIcon(pageId: string): ReactNode;
  /** The page's teamspace's icon, for the row of its members with roles of their own (group.teamspace). */
  teamspaceIcon?: string;
  /** Everyone a page above gives, or the teamspace's members with roles of their own, read as its row opens past the first ones shown. */
  loadPeople?(pageAboveId: string): Promise<PublicMutationInheritedPerson[]>;
}) {
  const { t } = useTranslation("topBar");
  const { phone } = useSidebarLayout(true);
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const [loaded, setLoaded] = useState<Readonly<Record<string, readonly PublicMutationInheritedPerson[]>>>({});
  const toggle = (group: PublicMutationInheritedGroup) => {
    setOpen(current => {
      const next = new Set(current);
      if (!next.delete(group.pageId)) next.add(group.pageId);
      return next;
    });
    if (loadPeople && !loaded[group.pageId] && group.count > group.people.length) {
      void loadPeople(group.pageId).then(people => setLoaded(current => ({ ...current, [group.pageId]: people })), () => undefined);
    }
  };
  // People at different roles make the closed row "혼합 액세스", as
  // the teamspace's row (TopBarShareTeamspace) says.
  const groupRole = (group: PublicMutationInheritedGroup) => group.mixed ? t("teamspaceMixedAccess") : sharePermissionLabel(group.role, t);
  return <>{groups.map(group => {
    const title = group.teamspace ? shareTeamspaceName(group.pageTitle) : shareParentTitle({ title: group.pageTitle, database: group.database });
    const expanded = open.has(group.pageId);
    // The tips name the page above, with its icon.
    // The teamspace's members with roles of their own go under its mark.
    const icon = group.teamspace ? <KeptIconGlyph icon={teamspaceIcon} fallback={nameInitial(title)} />
      : isClosedName(group.pageTitle) ? <UnseenPageIcon box={20} />
      : group.database ? <TableIcon size="small" aria-hidden="true" /> : pageIcon(group.pageId);
    const page = <ShareRowTipPage icon={icon} />;
    return <Fragment key={group.pageId}>
      {phone ? <SharePhoneGroupRow icon={icon} name={t("inheritedGroup", { title })} count={t("inheritedPeople", { count: group.count })}
        role={groupRole(group)} expanded={expanded} onPress={() => toggle(group)} data={{ "data-share-inherited-group": group.pageId }} />
        : <button type="button" className={`${styles.shareRow} ${inherited.groupRow}`} aria-expanded={expanded}
        onClick={() => toggle(group)} data-share-row data-share-inherited-group={group.pageId}>
        <span className={inherited.groupLead} aria-hidden="true">
          <ChevronRight size="regular" className={inherited.groupChevron} />
          {/* The teamspace's members under its square mark, as its own row has it (TopBarShareTeamspace). */}
          {group.teamspace ? <span className={`${access.teamspaceIcon} ${inherited.teamspaceLeadIcon}`}>{icon}</span>
            : <span className={inherited.groupIcon}>{icon}</span>}
        </span>
        <ShareRowTip className={styles.shareText}
          text={<Trans t={t} i18nKey={group.teamspace ? "topBar:rowTipInherited" : "topBar:rowTipGroup"} count={group.count} values={{ title }}
            components={{ page }} />}>
          <span className={inherited.groupTitle}>{t("inheritedGroup", { title })}</span>
          <span>{t("inheritedPeople", { count: group.count })}</span></ShareRowTip>
        {/* Closed, its role with the up-down mark that opens it. */}
        {expanded ? null : <span className={`${styles.sharePermission} ${inherited.teamspaceRole}`}>
          {groupRole(group)} <ChevronUpDown size="tiny" aria-hidden="true" /></span>}
      </button>}
      {expanded ? (loaded[group.pageId] ??
        group.people).map(person => { const note = sharePrincipalNote({ principalType: person.principalType, label: person.label,
          email: person.email, principalId: person.principalId },
          t);
      if (phone) {
        const face = person.principalType === "user" || person.userId
          ? <PersonAvatar className={phoneCss.avatar} userId={person.userId || person.principalId} name={person.label} size={40} />
          : <span className={`${phoneCss.avatar} ${styles.shareAvatar}`}>{nameInitial(person.label)}</span>;
        const text = <SharePhonePersonText name={person.label} you={false} role={sharePermissionLabel(person.role, t)}
          guest={<SharePersonMark guest={person.guest} restricted={person.restricted} />} />;
        return <SharePhonePerson key={`${person.principalType}:${person.principalId}`} face={face} data={{ "data-share-inherited-person": person.principalType }}>
          {text}
          <TopBarShareInheritedRole group={group} person={person} phoneRow={<>{face}{text}</>} disabled={disabled} readOnly={readOnly} widensOnly={widensOnly}
            teamspaceMemberRole={teamspaceMemberRole} roles={roles} onChange={onChange} onPages={onPages} />
        </SharePhonePerson>;
      }
      return <div key={`${person.principalType}:${person.principalId}`}
        className={`${styles.shareRow} ${inherited.person}`} data-share-row data-share-inherited-person={person.principalType}>
        {person.principalType === "user" || person.userId
          ? <PersonAvatar className={styles.shareAvatar} userId={person.userId || person.principalId} name={person.label} size={32} />
          : <span className={styles.shareAvatar}>{nameInitial(person.label)}</span>}
        <ShareRowTip className={styles.shareText}
          text={widensOnly ? t("rowTipHasAccess", { name: person.label })
            : <Trans t={t} i18nKey="topBar:rowTipInherited" values={{ title }} components={{ page }} />}>
          <span className={inherited.name}><span {...ownWords()}>{person.label}</span>
            <SharePersonMark guest={person.guest} restricted={person.restricted} /></span>
          {note ? <span>{note}</span> : null}</ShareRowTip>
        <TopBarShareInheritedRole group={group} person={person} disabled={disabled} readOnly={readOnly} widensOnly={widensOnly}
          teamspaceMemberRole={teamspaceMemberRole} roles={roles} onChange={onChange} onPages={onPages} />
      </div>; }) : null}
      {expanded && !loaded[group.pageId] && group.count > group.people.length
        ? <p className={phone ? phoneCss.groupMore : inherited.more}>{t("inheritedMore", { count: group.count - group.people.length })}</p> : null}
    </Fragment>;
  })}</>;
}

// A page at its teamspace's top unlinked from the teamspace's default says
// so of the teamspace.
const unlinkedKey = (teamspace: boolean | undefined, database: boolean) => teamspace
  ? database ? "topBar:unlinkedFromTeamspaceDatabase" : "topBar:unlinkedFromTeamspace"
  : database ? "topBar:unlinkedFromDatabase" : "topBar:unlinkedFrom";

/**
 * A page whose sharing is unlinked from its parent's says so at the top of
 * its share window: "권한 복원 옵션 보기" (⋯)
 * offers "기본값 보기", which opens the parent, and "설정 복원"; there is
 * no "무시하기" (×), its mark leads it and the parent is a link.
 * A database's says "이 데이터베이스의 …".
 * One at its teamspace's top unlinked from the teamspace's default names the
 * teamspace, whose members in its settings the name and "기본값 보기" open.
 * A phone's offers "복원" at its end instead of the menu, a blue word that
 * links the sharing back at once.
 */
export function TopBarShareUnlinkBanner({ unlink, database, href, disabled, onDefaults, onRestore }: {
  unlink: PublicMutationShareUnlink; database: boolean;
  /** Where its name goes, as "기본값 보기" does (shareUnlinkDefaultsHref). */
  href: string; disabled: boolean;
  onDefaults(): void; onRestore(): void;
}) {
  const { t } = useTranslation("topBar");
  const { phone } = useSidebarLayout(true);
  const trigger = useRef<HTMLButtonElement>(null), menu = useRef<HTMLDivElement>(null);
  const { state, menuProps, buttonProps, autoFocus } = useMenuButtonTrigger(trigger, disabled);
  const placement = usePopoverPlacement(menu, state.isOpen ? (size, viewport) => placeAround(
    popoverRectOf(trigger.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { align: "end", gap: 4 },
  ) : null, [state.isOpen], undefined, { kind: "menu", onEscape: state.close, onOutsidePress: state.close,
    inside: () => [trigger.current] });
  return <div className={`${inherited.banner} ${inherited.bannerUnlinked}`} role="note" data-share-unlink-banner>
    <UnlinkSharingIcon size="regular" aria-hidden="true" />
    <span><Trans t={t} i18nKey={unlinkedKey(unlink.teamspace, database)}
      values={{ title: unlink.teamspace ? unlink.parentTitle : shareParentTitle({ title: unlink.parentTitle, database: unlink.parentDatabase }) }}
      components={{ page: <a className={inherited.bannerLink} href={href} /> }} /></span>
    {phone ? <button type="button" className={inherited.bannerRestore} disabled={disabled} data-share-restore onClick={onRestore}>
      {t("restoreShort")}
    </button> : <button {...buttonProps} ref={trigger} aria-label={t("restoreOptions")} title={t("restoreOptions")} data-share-restore-options>
      <DotsHorizontal size="small" aria-hidden="true" />
    </button>}
    {state.isOpen ? createPortal(<div ref={menu} className={`${styles.sharePermissionMenu} ${inherited.bannerMenu}`}
      style={{ ...popoverPlacementStyle(placement), position: "fixed", right: "auto", bottom: "auto" }}>
      <NativeActionMenu {...menuProps} aria-label={t("restoreOptions")} autoFocus={autoFocus}>
        <NativeActionMenuItem id="defaults" onClick={() => { state.close(); onDefaults(); }}>
          <SlidersIcon size="regular" aria-hidden="true" />{t("viewDefaults")}</NativeActionMenuItem>
        <NativeActionMenuItem id="restore" disabled={disabled} onClick={() => { state.close(); onRestore(); }}>
          <RestoreIcon size="regular" aria-hidden="true" />{t("restoreSettings")}</NativeActionMenuItem>
      </NativeActionMenu>
    </div>, document.body) : null}
  </div>;
}
