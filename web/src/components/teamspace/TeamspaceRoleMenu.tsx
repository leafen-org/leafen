import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { CheckIcon, ChevronDown } from "@/icons/leafen";
import { dimmedRowTip } from "@/lib/dimmedRowTips";
import { useMenuButtonTrigger } from "@/lib/menuButtonTrigger";
import { NativeActionMenu, NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { TeamspaceMemberRole } from "@/teamspaceWire.generated";
import { memberOwnPageRole, memberPageRoleShown, TeamspaceMemberPageRoleList, TeamspaceMemberPageRoleRow, teamspaceMemberPageRoleChoices,
  teamspaceMemberPageRoleEntry, type TeamspaceMemberPageRole } from "./TeamspaceMemberPageRoleMenu";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { SettingsPhoneMenuScreen } from "@/components/settings/SettingsPhoneMenuScreen";
import { SettingsTouchMenuWindow } from "@/components/settings/SettingsTouchMenuWindow";
import styles from "./TeamspaceMembers.module.css";

const ROLES: TeamspaceMemberRole[] = ["owner", "member"];

/** A teamspace role: "팀스페이스 소유자" or
 * "팀스페이스 멤버", each with a line saying what it allows, and "제거" for a
 * member already in it; it opens from the button's start, right under it,
 * 280 wide in the member list and 264 in the invite window, the chosen
 * role's ✓ at its end. On a phone the role and its ⌄
 * open the whole "역할 선택" screen a workspace member's role opens there
 * (SettingsPhoneMenuScreen), its removal red; on a touch screen wider than
 * a phone, the window in the screen's middle a workspace member's role
 * opens there (SettingsTouchMenuWindow, as WorkspaceMemberRoleTouchWindow).
 * Where no one can be removed (a default teamspace's members), "제거" stays
 * dimmed and says why in the tip beside it, in one line (dimmedRowTip). The last owner's
 * row dims "팀스페이스 멤버" too, its reason beside it up to 300px wide. A member's row its
 * owners change ends with their own role on the teamspace's pages
 * (TeamspaceMemberPageRoleRow); while they have one, the button shows it
 * after "개별 ·", and
 * "팀스페이스 멤버" gives them the members' role again. A phone's screen and
 * a touch screen's window end the same way, their row opening the roles in
 * a screen of their own (teamspaceMemberPageRoleEntry). For the teamspace's
 * owners, another member's row ends with "활동 이력": that member's
 * activity on the pages they have full access to
 * (AccountHistoryDialog, the server's scoped history). */
export function TeamspaceRoleMenu({ value, disabled, compact = false, label, rolesLocked = false, openRole, onChange, onRemove, removeLocked,
  demoteLocked, pageRole, onHistory }: {
  value: TeamspaceMemberRole; disabled: boolean; compact?: boolean; label?: string;
  /** Shows the roles without letting them change, for one who may only remove. */
  rolesLocked?: boolean;
  /** The one role still chosen while the rest are locked: a workspace owner's own "팀스페이스 소유자". */
  openRole?: TeamspaceMemberRole;
  onChange(role: TeamspaceMemberRole): void; onRemove?(): void;
  /** Why "제거" can't remove here: it stays dimmed, saying so beside it. */
  removeLocked?: string;
  /** Why "팀스페이스 멤버" can't be chosen for this owner: dimmed, saying so beside it. */
  demoteLocked?: string;
  /** A member's own role on the teamspace's pages, for one who may change it. */
  pageRole?: TeamspaceMemberPageRole;
  /** Opens the member's activity history as far as the teamspace's owner may see it. */
  onHistory?(): void;
}) {
  const { t } = useTranslation(["teamspaceDialog", "workspaceSettingsDialog"]);
  const trigger = useRef<HTMLButtonElement>(null), menu = useRef<HTMLDivElement>(null);
  const { state, menuProps, buttonProps, autoFocus } = useMenuButtonTrigger(trigger, disabled);
  const placement = usePopoverPlacement(menu, state.isOpen ? (size, viewport) => placeAround(
    popoverRectOf(trigger.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { align: "start", gap: 0 },
  ) : null, [state.isOpen], undefined, { kind: "menu", onEscape: state.close, onOutsidePress: state.close,
    inside: () => [trigger.current, document.querySelector("[data-teamspace-page-role-menu]")], canRestoreFocus: () => !disabled });
  const name = (role: TeamspaceMemberRole) => t(role === "owner" ? "memberList.ownerRole" : "memberList.memberRole");
  // A role row is dimmed where the person may not change roles, or where the last owner would go.
  const roleLocked = (role: TeamspaceMemberRole) => rolesLocked && role !== value && role !== openRole
    || role === "member" && value === "owner" && Boolean(demoteLocked);
  const { phone, touch } = useSidebarLayout(true);
  const [screenOpen, setScreenOpen] = useState(false), [pageScreenOpen, setPageScreenOpen] = useState(false);
  const [list, setList] = useState<{ row: HTMLElement; at: HTMLElement | null } | null>(null);
  // The roles beside the menu go with it.
  useEffect(() => { if (!state.isOpen) setList(null); }, [state.isOpen]);
  // A member's own role, while it is higher than the members': "팀스페이스 멤버" is then not theirs.
  const own = value === "member" ? memberOwnPageRole(pageRole) : null;
  const chosen = (role: TeamspaceMemberRole) => value === role && !(role === "member" && own);
  const choose = (role: TeamspaceMemberRole) => { if (!chosen(role)) onChange(role); };
  const shown = own ? <><span className={styles.customMark}>{t("memberList.customRole")}</span><span>{t(`pageRoles.${own}`)}</span></>
    : <span>{name(value)}</span>;
  if (phone || touch) {
    const Choice = phone ? SettingsPhoneMenuScreen : SettingsTouchMenuWindow;
    return <>
      <button type="button" className={compact ? styles.roleButtonCompact : styles.roleButton} aria-label={label ?? name(value)}
        aria-haspopup="dialog" aria-expanded={screenOpen} disabled={disabled} data-teamspace-role={value} onClick={() => setScreenOpen(true)}>
        {shown}<ChevronDown size="tiny" aria-hidden="true" />
      </button>
      {screenOpen ? <Choice title={t("workspaceSettingsDialog:memberRoleMenuTitle")} label={label ?? name(value)}
        current={own ? "page-role" : value} close={() => setScreenOpen(false)}
        data={phone ? { "data-teamspace-role-screen": "" } : { "data-teamspace-role-window": "" }}
        rows={[...ROLES.map((role) => ({ key: role, label: name(role), disabled: roleLocked(role),
          description: t(role === "owner" ? "memberList.ownerRoleDescription" : "memberList.memberRoleDescription"),
          data: { "data-teamspace-role-option": role }, run: () => choose(role) })),
        ...(onRemove ? [{ key: "remove", label: t("memberList.remove"), danger: true, separatorBefore: false, disabled: Boolean(removeLocked),
          data: { "data-teamspace-role-remove": "" }, run: onRemove }] : []),
        // Their own role on the teamspace's pages, as the computer's menu ends (teamspaceMemberPageRoleEntry).
        ...(pageRole && value === "member" ? [teamspaceMemberPageRoleEntry(pageRole, () => setPageScreenOpen(true))] : []),
        ...(onHistory ? [{ key: "history", label: t("workspaceSettingsDialog:accountHistory.title"), data: { "data-teamspace-member-history": "" }, run: onHistory }] : [])]} /> : null}
      {pageScreenOpen && pageRole ? <Choice title={t("memberList.pageRole")} label={t("memberList.pageRoleMenu")}
        current={memberPageRoleShown(pageRole)} close={() => setPageScreenOpen(false)} rows={teamspaceMemberPageRoleChoices(pageRole)}
        data={phone ? { "data-teamspace-page-role-screen": "" } : { "data-teamspace-page-role-window": "" }} /> : null}
    </>;
  }
  return <>
    <button {...buttonProps} ref={trigger} className={compact ? styles.roleButtonCompact : styles.roleButton} aria-label={label ?? name(value)}
      data-teamspace-role={value} data-teamspace-page-role={own ?? undefined}>
      {shown}<ChevronDown size="tiny" aria-hidden="true" />
    </button>
    {state.isOpen ? createPortal(<div ref={menu} className={styles.roleMenu} data-role-menu={compact ? "invite" : "member"}
      style={{ ...popoverPlacementStyle(placement), position: "fixed", right: "auto", bottom: "auto" }}>
      <NativeActionMenu {...menuProps} aria-label={label ?? name(value)} autoFocus={autoFocus}>
        {ROLES.map((role) => <NativeActionMenuItem id={role} key={role} role="menuitemradio" aria-checked={chosen(role)} aria-label={name(role)}
          disabled={roleLocked(role)} {...(role === "member" && value === "owner" ? dimmedRowTip(demoteLocked) : {})}
          onClick={() => { state.close(); choose(role); }}>
          <span className={styles.roleText}><span>{name(role)}</span>
            <span>{t(role === "owner" ? "memberList.ownerRoleDescription" : "memberList.memberRoleDescription")}</span></span>
          {chosen(role) ? <CheckIcon className={`${styles.roleCheck} ${styles.roleCheckTop}`} size="small" aria-hidden="true" /> : null}
        </NativeActionMenuItem>)}
        {onRemove ? <NativeActionMenuItem id="remove" className={styles.roleRemove} disabled={Boolean(removeLocked)} {...dimmedRowTip(removeLocked, "widest")}
          onClick={() => { state.close(); onRemove(); }}>{t("memberList.remove")}</NativeActionMenuItem> : null}
        {pageRole && value === "member" ? <TeamspaceMemberPageRoleRow pageRole={pageRole} open={Boolean(list)}
          onOpen={(row, at) => setList({ row, at })} /> : null}
        {onHistory ? <NativeActionMenuItem id="history" data-teamspace-member-history=""
          onClick={() => { state.close(); onHistory(); }}>{t("workspaceSettingsDialog:accountHistory.title")}</NativeActionMenuItem> : null}
      </NativeActionMenu>
      {list && pageRole ? <TeamspaceMemberPageRoleList row={list.row} at={list.at} pageRole={pageRole} onClose={() => setList(null)}
        onChoose={(role) => { setList(null); state.close(); pageRole.onChoose(role); }} /> : null}
    </div>, document.body) : null}
  </>;
}
