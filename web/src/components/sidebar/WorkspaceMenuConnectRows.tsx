import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { McpTokenIcon } from "@/icons/leafen";
import { DeviceMobileIcon } from "@/icons/leafen/deviceIcons";
import { DeviceSignInDialog } from "@/components/account/DeviceSignInDialog";
import { AgentConnectDialog } from "@/components/settings/AgentConnectDialog";
import { NativeActionMenuItem } from "@/lib/nativeActionMenu";
import type { Session, Workspace } from "@/types";
import { styles } from "./sidebarStyles";

type ConnectWindow = "device" | "agent";

/**
 * The workspace menu's ways in for people and agents (the code a new device
 * signs in with and the text an agent connects with had lain three levels
 * down in the settings):
 * "새 기기 로그인" shows the account's QR and one-time code at once, "AI
 * 에이전트 연결" the one text an agent connects with, each in a window of
 * its own. The sign-in screen's hints name the first. The same rows stand
 * in the desktop menu, under "내 다른 계정 추가", and in a phone's "계정과
 * 워크스페이스" sheet, over its foot; the settings keep theirs. Everyone in
 * the workspace has the row, as everyone has the agents' settings
 * (settingsWindowModel): a restricted member's agent works as they do, and a
 * guest's on the pages shared with them, with the guest's own access — where
 * the host organization turned guests' agents off its text says why. Someone
 * in no workspace has it too: their agent uses the messenger, the drive and
 * the apps.
 */
export function useWorkspaceMenuConnect({ session, workspace, inNone }: {
  session: Session;
  workspace: Workspace | null;
  /** The list was read and holds none: without a workspace and this, it is still to come. */
  inNone: boolean;
}): { rows: (closeMenu: () => void) => ReactNode; windows: ReactNode } {
  const { t } = useTranslation(["sidebar", "workspaceSettingsDialog"]);
  const [open, setOpen] = useState<ConnectWindow | null>(null);
  const rows = (closeMenu: () => void) => (
    <>
      <NativeActionMenuItem type="button" className={styles.workspaceMenuItem} data-workspace-menu-item data-workspace-menu-device
        role="menuitem" onClick={() => { closeMenu(); setOpen("device"); }}>
        <DeviceMobileIcon size="regular" aria-hidden="true" />
        <span>{t("workspaceSettingsDialog:addDevice")}</span>
      </NativeActionMenuItem>
      {workspace || inNone ? (
        <NativeActionMenuItem type="button" className={styles.workspaceMenuItem} data-workspace-menu-item data-workspace-menu-agent
          role="menuitem" onClick={() => { closeMenu(); setOpen("agent"); }}>
          <McpTokenIcon size="regular" aria-hidden="true" />
          <span>{t("sidebar:connectAgent")}</span>
        </NativeActionMenuItem>
      ) : null}
    </>
  );
  const windows = open === "device" ? <DeviceSignInDialog session={session} onClose={() => setOpen(null)} />
    : open === "agent" ? <AgentConnectDialog session={session} workspaceId={workspace?.id ?? null} guest={workspace?.guest === true}
      onClose={() => setOpen(null)} />
    : null;
  return { rows, windows };
}
