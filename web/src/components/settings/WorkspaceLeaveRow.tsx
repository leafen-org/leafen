import { useId } from "react";
import { useTranslation } from "react-i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import type { Session, Workspace } from "@/types";
import { styles as overviewStyles } from "./workspaceSettingsOverviewStyles";
import general from "./WorkspaceGeneral.module.css";
import { useWorkspaceLeaving } from "./useWorkspaceLeaving";

/**
 * 위험 구역's "워크스페이스 나가기": its title 14/20 500, its words 13/18
 * grey and a red-tinted 28-tall button — 일반's for everyone in the
 * workspace, its owners over "워크스페이스 삭제하기", and a phone's first
 * screen for anyone in it, over "워크스페이스 삭제하기" and deleting the account (the
 * phone passes the account's row classes, so it stands as the rows around
 * it). Leaving asks first, in its own words and buttons — the question
 * naming the workspace, the button "나가기" — and goes as every place's does
 * (useWorkspaceLeaving). A guest's is the same: leaving takes every page of
 * the workspace shared with them away.
 */
export function WorkspaceLeaveRow({ session, workspace, onWorkspaceLeft, classes = overviewStyles }: {
  session: Session;
  workspace: Workspace;
  onWorkspaceLeft: () => Promise<void>;
  classes?: Record<string, string>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const titleId = useId();
  const { leave, busy, error } = useWorkspaceLeaving({ session, workspace, onWorkspaceLeft });

  async function askAndLeave() {
    if (await confirmAction({ message: t("memberLeaveConfirm", { workspace: workspace.name }), detail: t(workspace.guest ? "guestLeaveDetail" : "memberLeaveDetail"),
      confirmLabel: t("memberLeaveAction"), danger: true })) await leave();
  }

  return (
    <>
      <div className={classes.securityRow} aria-labelledby={titleId} data-workspace-leave>
        <div className={classes.securityInstruction}>
          <strong id={titleId}>{t("memberLeaveWorkspace")}</strong>
          <span>{t("memberLeaveWorkspaceDesc")}</span>
        </div>
        <button type="button" className={general.danger} disabled={busy} onClick={() => void askAndLeave()}>
          {t("memberLeaveWorkspace")}
        </button>
      </div>
      {error ? <div className={general.message} data-tone="error" role="alert">{error}</div> : null}
    </>
  );
}
