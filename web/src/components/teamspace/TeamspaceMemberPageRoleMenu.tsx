import { useCallback, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { i18next } from "@/i18n";
import { CheckIcon, ChevronDown } from "@/icons/leafen";
import { dimmedRowTip } from "@/lib/dimmedRowTips";
import { NativeActionMenu, NativeActionMenuItem, NativeMenuSeparator } from "@/lib/nativeActionMenu";
import { popoverPlacementStyle, popoverRectOf, usePopoverPlacement, POPOVER_MARGIN } from "@/lib/popoverPlacement";
import { inlineEndKey, readsRightToLeft } from "@/lib/readingDirection";
import type { TeamspacePageRole } from "@/teamspaceWire.generated";
import type { SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";
import styles from "./TeamspaceMembers.module.css";

// The roles in order, the widest first.
const PAGE_ROLES: TeamspacePageRole[] = ["full_access", "edit", "comment", "view"];
const rank = (role: string) => PAGE_ROLES.length - PAGE_ROLES.indexOf(role as TeamspacePageRole);

/** A member's own role on a teamspace's pages, as their row's menu offers it:
 * `own` is theirs ('' for the teamspace members' role, `floor`). */
export type TeamspaceMemberPageRole = { own: TeamspacePageRole | ""; floor: TeamspacePageRole; onChoose(role: TeamspacePageRole): void };

/** The role a member has on the teamspace's pages: their own, or its members'. One of their own the
 * members' role has come up to stays theirs. */
export function memberPageRoleShown(pageRole: TeamspaceMemberPageRole) {
  return pageRole.own && rank(pageRole.own) >= rank(pageRole.floor) ? pageRole.own : pageRole.floor;
}

/** The member's own role on the teamspace's pages, while they have one. */
export function memberOwnPageRole(pageRole: TeamspaceMemberPageRole | undefined) {
  return pageRole?.own && rank(pageRole.own) >= rank(pageRole.floor) ? pageRole.own : null;
}

/**
 * A member's row's last line in their role menu: a line under "제거", then the row, its reason
 * in the dark tip beside it; while the member has a role of their own it
 * shows that role with its ⌄ at its end and takes the ✓ "팀스페이스 멤버"
 * had. Pressed, or → on it, it opens the roles beside its value
 * (TeamspaceMemberPageRoleList, drawn outside the menu's list).
 */
export function TeamspaceMemberPageRoleRow({ pageRole, open, onOpen }: {
  pageRole: TeamspaceMemberPageRole; open: boolean; onOpen(row: HTMLElement, value: HTMLElement | null): void;
}) {
  const { t } = useTranslation("teamspaceDialog");
  const value = useRef<HTMLSpanElement>(null);
  const latest = useRef(onOpen); latest.current = onOpen;
  const unbind = useRef<(() => void) | null>(null);
  const own = memberOwnPageRole(pageRole) ?? "";
  const bind = useCallback((element: HTMLDivElement | HTMLAnchorElement | null) => {
    unbind.current?.(); unbind.current = null;
    if (!element) return;
    const target: HTMLElement = element;
    target.setAttribute("aria-haspopup", "menu");
    const key = (event: KeyboardEvent) => {
      if (event.key !== inlineEndKey(target)) return;
      event.preventDefault();
      latest.current(target, value.current);
    };
    target.addEventListener("keydown", key);
    unbind.current = () => target.removeEventListener("keydown", key);
  }, []);
  const row = useRef<HTMLElement | null>(null);
  return <>
    <NativeMenuSeparator className={styles.roleSeparator} />
    <NativeActionMenuItem id="page-role" className={styles.pageRoleRow} role="menuitemradio" aria-checked={Boolean(own)}
      aria-expanded={open} actionRef={(element) => { row.current = element; bind(element); }} data-teamspace-page-role-row={own || "members"}
      {...dimmedRowTip(t("memberList.pageRoleTip"), "wide")} onClick={() => { if (row.current) onOpen(row.current, value.current); }}>
      <span>{t("memberList.pageRole")}</span>
      <span ref={value} className={styles.pageRoleValue} data-shown={own ? "true" : undefined} aria-hidden={own ? undefined : true}>
        <span>{t(`pageRoles.${memberPageRoleShown(pageRole)}`)}</span><ChevronDown size="tiny" aria-hidden="true" />
      </span>
      {own ? <CheckIcon className={styles.roleCheck} size="small" aria-hidden="true" /> : null}
    </NativeActionMenuItem>
  </>;
}

/**
 * The roles a member may have on a teamspace's pages, beside their row's
 * "사용 권한 설정":
 * 264 wide, 4px past the row's value on its end side, from the row's top
 * where it fits under it and else up to the row's foot; its name in the
 * secondary colour over the four page roles, what each allows under it as
 * the members' role menu says; the members' own role marked "기본", the one
 * the member has ✓; one under the members' dimmed, saying why beside it.
 */
export function TeamspaceMemberPageRoleList({ row, at, pageRole, onClose, onChoose }: {
  row: HTMLElement; at: HTMLElement | null; pageRole: TeamspaceMemberPageRole;
  onClose(): void; onChoose(role: TeamspacePageRole): void;
}) {
  const { t } = useTranslation("teamspaceDialog");
  const ref = useRef<HTMLDivElement>(null);
  const shown = memberPageRoleShown(pageRole);
  const placement = usePopoverPlacement(ref, (size, viewport) => {
    const rowBox = popoverRectOf(row) ?? { top: 0, bottom: 0, left: 0, right: 0 };
    const valueBox = popoverRectOf(at) ?? rowBox;
    const fitsUnder = rowBox.top + size.height <= viewport.height - POPOVER_MARGIN;
    const side = readsRightToLeft(row) ? "left" : "right";
    return { anchor: { ...rowBox, left: valueBox.left, right: valueBox.right }, placement: `${side}-${fitsUnder ? "start" : "end"}`, gap: 4, options: {} };
  }, [row, at], undefined, { kind: "submenu", inside: () => [row], onEscape: onClose, onOutsidePress: onClose,
    returnFocusRef: { current: row }, initialFocus: "first" });
  const label = t("memberList.pageRoleMenu");
  return createPortal(<div ref={ref} className={styles.roleMenu} data-role-menu="page" data-teamspace-page-role-menu=""
    style={{ ...popoverPlacementStyle(placement), position: "fixed", right: "auto", bottom: "auto" }}>
    <div className={styles.pageRoleHead}>{label}</div>
    <NativeActionMenu aria-label={label} selectionMode="single" selectedKeys={[shown]} autoFocus>
      {PAGE_ROLES.map((role) => {
        const below = rank(role) < rank(pageRole.floor);
        return <NativeActionMenuItem id={role} key={role} role="menuitemradio" aria-checked={shown === role} aria-label={t(`pageRoles.${role}`)}
          disabled={below} data-teamspace-page-role={role} {...(below ? dimmedRowTip(t("memberList.pageRoleBelow"), "wide") : {})}
          onClick={() => onChoose(role)}>
          <span className={styles.roleText}>
            <span className={styles.pageRoleName}><span>{t(`pageRoles.${role}`)}</span>
              {role === pageRole.floor ? <span className={styles.pageRoleBadge}>{t("memberList.pageRoleDefault")}</span> : null}</span>
            {role === "view" ? null : <span>{t(`pageRoles.${role}Description`)}</span>}
          </span>
          {shown === role ? <CheckIcon className={`${styles.roleCheck} ${role === "view" ? "" : styles.roleCheckTop}`} size="small" aria-hidden="true" /> : null}
        </NativeActionMenuItem>;
      })}
    </NativeActionMenu>
  </div>, document.body);
}

/**
 * The same on a phone or a touch screen, where the role menu takes the
 * settings screens' shape (SettingsPhoneMenuScreen, SettingsTouchMenuWindow):
 * a computer's rule holds in their shape. The menu's last row,
 * set apart under "제거", says what it sets under its name and shows the
 * member's own role while they have one, opening a screen of the four roles
 * (teamspaceMemberPageRoleChoices).
 */
export function teamspaceMemberPageRoleEntry(pageRole: TeamspaceMemberPageRole, open: () => void): SidebarMenuRow {
  const own = memberOwnPageRole(pageRole);
  return { key: "page-role", label: i18next.t("teamspaceDialog:memberList.pageRole"), description: i18next.t("teamspaceDialog:memberList.pageRoleTip"),
    value: own ? i18next.t(`teamspaceDialog:pageRoles.${own}`) : undefined, separatorBefore: true, next: true,
    data: { "data-teamspace-page-role-row": own || "members" }, run: open };
}

/** The four roles as the computer's list beside the row has them: what each allows, the members' one
 * marked "기본", one under it dimmed (its reason in a touch window's tip). The member's is the screen's `current`. */
export function teamspaceMemberPageRoleChoices(pageRole: TeamspaceMemberPageRole): SidebarMenuRow[] {
  return PAGE_ROLES.map((role) => {
    const below = rank(role) < rank(pageRole.floor);
    return { key: role, label: i18next.t(`teamspaceDialog:pageRoles.${role}`),
      note: role === pageRole.floor ? i18next.t("teamspaceDialog:memberList.pageRoleDefault") : undefined,
      description: role === "view" ? undefined : i18next.t(`teamspaceDialog:pageRoles.${role}Description`),
      disabled: below, title: below ? i18next.t("teamspaceDialog:memberList.pageRoleBelow") : undefined,
      data: { "data-teamspace-page-role": role }, run: () => pageRole.onChoose(role) };
  });
}

/**
 * The question before a member's own role on the teamspace's pages
 * changes: whether to change the person's
 * role, over a grey line saying the teamspace's unlinked pages keep their
 * sharing, and red words on a red outline, "액세스 변경", over "취소".
 */
export function teamspacePageRoleQuestion(name: string) {
  return {
    message: i18next.t("teamspaceDialog:memberList.pageRoleQuestion", { name }),
    detail: i18next.t("teamspaceDialog:memberList.removeQuestionDetail"),
    confirmLabel: i18next.t("teamspaceDialog:memberList.dropOwnConfirmLabel"), danger: true,
  };
}

/**
 * The question before the members' role goes above roles members have
 * of their own: one line saying raising it takes some of
 * those away, asking whether to go on, over a red-filled button that says so and "취소";
 * none where it only meets them or goes down.
 */
export function teamspacePageRoleRaiseQuestion() {
  return {
    message: i18next.t("teamspaceDialog:pageRoleRaise"),
    confirmLabel: i18next.t("teamspaceDialog:memberList.dropOwnConfirmLabel"), danger: "filled" as const,
  };
}

/** Whether raising the members' role to `role` passes a role one of them has of their own. */
export function teamspacePageRoleRaiseDrops(role: TeamspacePageRole, own: ReadonlyArray<TeamspacePageRole | "" | undefined>) {
  return own.some((value) => value && rank(value) < rank(role));
}
