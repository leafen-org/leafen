import { useLayoutEffect, useRef, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { ChevronLeft } from "@/icons/leafen";
import { PhoneSheetGroup, PhoneSheetRow, phoneSheetStyles as sheet } from "@/components/shell/PhoneSheet";
import { SettingsSectionIcon, useSettingsLabels } from "./settingsWindowLabels";
import type { AccountSettingsSection } from "@/components/account/AccountSettingsPage";
import { AccountPhoneDangerZone } from "@/components/account/AccountSecurityShare";
import type { Session, Workspace } from "@/types";
import { styles as accountStyles } from "@/components/account/accountSettingsStyles";
import { useWorkspaceSettingsOverview } from "./useWorkspaceSettingsOverview";
import { WorkspaceDeleteRow } from "./WorkspaceDeleteRow";
import { WorkspaceLeaveRow } from "./WorkspaceLeaveRow";
import { canManageWorkspace } from "./workspaceSettingsPageModel";
import { settingsGroups, type SettingsAccess, type SettingsGroup, type SettingsSection } from "./settingsWindowModel";
import { SERVER_ADMIN_LINE } from "@/components/serverAdmin/serverAdminModel";
import phoneStyles from "./SettingsPhone.module.css";
import styles from "./SettingsWindow.module.css";

/**
 * A phone's settings:
 * a whole screen under a 44px head — "‹" at its left, which leaves it, and
 * "설정" on the head's top line in its middle, over a hairline — and under it
 * one long screen of the person's own settings, a section after another,
 * each under its 20px title in the order of the window's list, the password
 * and passkeys at the top of "기본 설정", then
 * "위험 구역" with leaving the workspace and the workspace's and the
 * account's deletion; the other sections are rows at its end, in the parts
 * of the window's list (phoneMoreGroups), each
 * opening a screen of its own whose "‹" comes back to them.
 */
export const PHONE_SETTINGS_SECTIONS: readonly AccountSettingsSection[] = ["account", "preferences", "notifications", "servers"];

/**
 * The phone settings' head; a screen that stands alone has "완료" at its
 * end in place of "‹".
 */
export function SettingsPhoneHead({ title, titleId, onBack, onDone }: { title: string; titleId: string; onBack?(): void; onDone?(): void }) {
  const { t } = useTranslation("common");
  return (
    <div className={`${sheet.head} ${phoneStyles.phoneHead}`} data-settings-phone-head data-done={onDone ? "true" : undefined}>
      <span className={sheet.headSide}>
        {onBack ? <button type="button" className={`${sheet.headButton} ${sheet.headBack}`} aria-label={t("actions.back")} data-settings-phone-back onClick={onBack}>
          <ChevronLeft size="regular" aria-hidden="true" />
        </button> : null}
      </span>
      <strong id={titleId} className={sheet.title}>{title}</strong>
      <span className={`${sheet.headSide} ${sheet.headEnd}`}>
        {onDone ? <button type="button" className={sheet.headButton} data-settings-phone-done onClick={onDone}>{t("actions.done")}</button> : null}
      </span>
    </div>
  );
}

/**
 * Where the focus goes as the phone's settings put one screen in the place
 * of another (a row of the long screen opened, the email page): the row or
 * button pressed went with the screen before, and its place is the head of
 * the new one, whose "‹" leads back to it — so the focus goes to the head's
 * first button, as a computer's list keeps it on the item pressed. Left to
 * the window's own rule (keepModalFocus), it went to the screen's first
 * control that raises no keyboard, partway down (2026-11-16: 일반's icon
 * button), and before that to its first field, raising the keyboard over
 * the screen. A tap in iOS Safari gives the row no focus: the window keeps
 * it, and it stays there. Called on every screen; `screen` is null off a phone.
 */
export function useSettingsPhoneScreenFocus(panelRef: RefObject<HTMLElement | null>, screen: string | null) {
  const shown = useRef(screen);
  useLayoutEffect(() => {
    if (shown.current === screen) return;
    shown.current = screen;
    const active = document.activeElement;
    if (screen === null || (active && active !== document.body && active !== document.documentElement)) return;
    panelRef.current?.parentElement?.querySelector<HTMLElement>("[data-settings-phone-head] button")?.focus({ preventScroll: true });
  }, [panelRef, screen]);
}

/** One of the long screen's sections under its 20px title. */
export function SettingsPhoneSection({ part, title, children }: { part: string; title: string; children: ReactNode }) {
  return (
    <section className={phoneStyles.phoneSection} data-settings-part={part} aria-label={title}>
      <h2 className={phoneStyles.phoneSectionTitle}>{title}</h2>
      {children}
    </section>
  );
}

/** What the phone's "위험 구역" needs for the workspace's own rows, besides the workspace: the window's. */
export type SettingsPhoneWorkspace = {
  workspaces: Workspace[];
  onWorkspaceChange(workspace: Workspace): void;
  onWorkspaceDeleted(workspaceId: string): void | Promise<void>;
  onWorkspaceRefresh(): Promise<void>;
};

/**
 * "위험 구역" after the person's own sections, the workspace's rows over
 * deleting the account: "워크스페이스 나가기" for anyone in it, its owners
 * too, then for its owner "워크스페이스 삭제하기", whose 일반 screen leaves
 * it here (WorkspaceSettingsOverview) — one screen holds them all, as its
 * 일반 holds a member's leaving too.
 */
export function SettingsPhoneDangerZone({ session, onDeleted, workspace, owned, onNavigate }: {
  session: Session;
  onDeleted: () => void;
  workspace: Workspace | null;
  owned: SettingsPhoneWorkspace;
  /** Closes the settings on another of the app's addresses, as leaving does. */
  onNavigate(path: string): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const ownWorkspace = workspace && !workspace.guest && canManageWorkspace(workspace) ? workspace : null;
  return (
    <SettingsPhoneSection part="section-danger" title={t("dangerZoneTitle")}>
      <AccountPhoneDangerZone session={session} onDeleted={onDeleted}
        before={<>
          {workspace ? <WorkspaceLeaveRow session={session} workspace={workspace} onNavigate={onNavigate}
            onWorkspaceRefresh={owned.onWorkspaceRefresh} classes={accountStyles} /> : null}
          {ownWorkspace ? <SettingsPhoneWorkspaceDelete session={session} workspace={ownWorkspace} owned={owned} /> : null}
        </>} />
    </SettingsPhoneSection>
  );
}

function SettingsPhoneWorkspaceDelete({ session, workspace, owned: { workspaces, onWorkspaceChange, onWorkspaceDeleted } }:
  { session: Session; workspace: Workspace; owned: SettingsPhoneWorkspace }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const overview = useWorkspaceSettingsOverview({ session, workspace, workspaces, canManageWorkspace: true,
    onWorkspaceChange, onWorkspaceDeleted, message: t });
  return <WorkspaceDeleteRow session={session} workspace={workspace} workspaces={workspaces} overview={overview} classes={accountStyles} />;
}

/** The window's parts less what the phone's long screen shows whole. */
export function phoneMoreGroups(access: SettingsAccess): SettingsGroup[] {
  const shown = new Set<SettingsSection>(PHONE_SETTINGS_SECTIONS);
  return settingsGroups(access).map((group) => ({ ...group, sections: group.sections.filter((section) => !shown.has(section)) }))
    .filter((group) => group.sections.length > 0);
}

/** The sections past the person's own, as rows under their parts' names. */
export function SettingsPhoneMore({ groups, newVersion, onOpen }: {
  groups: SettingsGroup[];
  /** A newer version marks the server management page's row, as it does the list's item (updatesSeen.ts). */
  newVersion: boolean;
  onOpen(section: SettingsSection): void;
}) {
  const labels = useSettingsLabels();
  if (groups.length === 0) return null;
  return (
    <div className={phoneStyles.phoneMore} data-settings-part="phone-more">
      {groups.map((group) => (
        <PhoneSheetGroup key={group.id} label={labels.group(group.id)}>
          {group.sections.map((item) => (
            <PhoneSheetRow key={item} icon={<SettingsSectionIcon section={item} />} label={labels.section(item)}
              value={item === SERVER_ADMIN_LINE && newVersion
                ? <span className={styles.updateMarker} data-update-available aria-label={labels.newVersion} /> : undefined}
              data={{ "data-settings-section": item }} onPress={() => onOpen(item)} />
          ))}
        </PhoneSheetGroup>
      ))}
    </div>
  );
}
