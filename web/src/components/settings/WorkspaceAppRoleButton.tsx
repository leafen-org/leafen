import { useTranslation } from "react-i18next";
import { ChevronRight } from "@/icons/leafen";
import styles from "./WorkspaceMemberRoleMenu.module.css";
import { workspaceMemberRoleName } from "./WorkspaceMemberRoleMenu";

/** An app's row in 연결, as a link to it names it (settingsFoundRow.ts). */
export function appSettingsRow(userId: string) {
  return `app:${userId}`;
}

/**
 * An app's role among the members, for one who may change it: in the look of
 * a person's role, but what it is and whether it stays are its connection's,
 * so it opens the app's row in 연결, which changes both.
 */
export function WorkspaceAppRoleButton({ name, onOpen }: { name: string; onOpen(): void }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <button type="button" className={styles.button} aria-label={t("appAccountManageNamed", { name })} title={t("appAccountManage")}
      data-workspace-app-role onClick={onOpen}>
      <span>{workspaceMemberRoleName(t, "member")}</span><ChevronRight size="tiny" aria-hidden="true" />
    </button>
  );
}
