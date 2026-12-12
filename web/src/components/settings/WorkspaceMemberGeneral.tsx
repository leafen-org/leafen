import { useTranslation } from "react-i18next";
import type { Session, Workspace } from "@/types";
import { styles } from "./workspaceSettingsOverviewStyles";
import { WorkspaceIdSection } from "./WorkspaceSettingsOverview";
import { WorkspaceLeaveRow } from "./WorkspaceLeaveRow";

/**
 * 일반 of someone who doesn't manage the workspace: 위험 구역 with
 * "워크스페이스 나가기" (WorkspaceLeaveRow), then the workspace's ID.
 */
export function WorkspaceMemberGeneral({ session, workspace, onNavigate, onWorkspaceRefresh }: {
  session: Session;
  workspace: Workspace;
  /** Closes the settings window on another of the app's addresses. */
  onNavigate?: (path: string) => void;
  onWorkspaceRefresh: () => Promise<void>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <>
      <section className={styles.section} aria-label={t("dangerZoneTitle")}>
        <div className={styles.sectionTitle}>{t("dangerZoneTitle")}</div>
        <WorkspaceLeaveRow session={session} workspace={workspace} onNavigate={onNavigate} onWorkspaceRefresh={onWorkspaceRefresh} />
      </section>
      <WorkspaceIdSection workspaceId={workspace.id} member={!workspace.guest} />
    </>
  );
}
