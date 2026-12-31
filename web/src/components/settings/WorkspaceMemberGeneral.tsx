import { useTranslation } from "react-i18next";
import type { Session, Workspace } from "@/types";
import { styles } from "./workspaceSettingsOverviewStyles";
import { WorkspaceIdSection } from "./WorkspaceSettingsOverview";
import { WorkspaceLeaveRow } from "./WorkspaceLeaveRow";

/**
 * 일반 of someone who doesn't manage the workspace: 위험 구역 with
 * "워크스페이스 나가기" (WorkspaceLeaveRow), then the workspace's ID.
 */
export function WorkspaceMemberGeneral({ session, workspace, onWorkspaceLeft }: {
  session: Session;
  workspace: Workspace;
  onWorkspaceLeft: () => Promise<void>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <>
      <section className={styles.section} aria-label={t("dangerZoneTitle")}>
        <div className={styles.sectionTitle}>{t("dangerZoneTitle")}</div>
        <WorkspaceLeaveRow session={session} workspace={workspace} onWorkspaceLeft={onWorkspaceLeft} />
      </section>
      <WorkspaceIdSection workspaceId={workspace.id} member={!workspace.guest} />
    </>
  );
}
