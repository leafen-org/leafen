import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { confirmAction } from "@/components/ConfirmActionDialog";
import type { Session, Workspace } from "@/types";
import { workspaceMembershipErrorCodes } from "@/workspaceMembershipWire.generated";
import { styles as overviewStyles } from "./workspaceSettingsOverviewStyles";
import general from "./WorkspaceGeneral.module.css";
import { errorField } from "@/lib/errorField";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { PAGES_PATH } from "@/lib/pagesEntrance";

/**
 * 위험 구역's "워크스페이스 나가기": its title 14/20 500, its words 13/18
 * grey and a red-tinted 28-tall button — 일반's for everyone in the
 * workspace, its owners over "워크스페이스 삭제하기", and a phone's first
 * screen for anyone in it, over "워크스페이스 삭제하기" and deleting the account (the
 * phone passes the account's row classes, so it stands as the rows around
 * it). Leaving asks first, in its own words and buttons — the question
 * naming the workspace, the button "나가기"; one the identity provider
 * keeps here is told so, and the workspace's only owner that it keeps them
 * until another is made one, as their own row in 사람 says. A guest's is
 * the same: leaving takes every page of the workspace shared with them away.
 */
export function WorkspaceLeaveRow({ session, workspace, onNavigate, onWorkspaceRefresh, classes = overviewStyles }: {
  session: Session;
  workspace: Workspace;
  /** Closes the settings window on another of the app's addresses. */
  onNavigate?: (path: string) => void;
  onWorkspaceRefresh: () => Promise<void>;
  classes?: Record<string, string>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const titleId = useId();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function leave() {
    if (!await confirmAction({ message: t("memberLeaveConfirm", { workspace: workspace.name }), detail: t(workspace.guest ? "guestLeaveDetail" : "memberLeaveDetail"),
      confirmLabel: t("memberLeaveAction"), danger: true })) return;
    setBusy(true);
    setError("");
    try {
      if (workspace.guest) await api.removeWorkspaceGuests(session, workspace.id, [session.user.id]);
      else await api.revokeWorkspaceMember(session, workspace.id, session.user.id);
      // The pages' start, in the workspace shown next (lib/pagesEntrance.ts).
      onNavigate?.(PAGES_PATH);
      await onWorkspaceRefresh();
    } catch (reason) {
      const code = errorField(reason, "code");
      if (code === workspaceMembershipErrorCodes.memberConflict) {
        await confirmAction({ message: t("memberOwnerStays"), detail: t("memberOwnerStaysDetail"),
          confirmLabel: t("memberOwnerStaysOk"), cancelLabel: null });
      } else {
        setError(heldRefusalReason(reason) || t(code === workspaceMembershipErrorCodes.memberLeaveManaged ? "memberLeaveManaged" : "memberRemoveFailed"));
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className={classes.securityRow} aria-labelledby={titleId} data-workspace-leave>
        <div className={classes.securityInstruction}>
          <strong id={titleId}>{t("memberLeaveWorkspace")}</strong>
          <span>{t("memberLeaveWorkspaceDesc")}</span>
        </div>
        <button type="button" className={general.danger} disabled={busy} onClick={() => void leave()}>
          {t("memberLeaveWorkspace")}
        </button>
      </div>
      {error ? <div className={general.message} data-tone="error" role="alert">{error}</div> : null}
    </>
  );
}
