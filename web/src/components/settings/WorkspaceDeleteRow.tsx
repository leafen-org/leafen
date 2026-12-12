import { FormEvent, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { Session, Workspace } from "@/types";
import { AccountSecurityDialog } from "@/components/account/AccountSecurityDialog";
import cardStyles from "@/components/account/AccountCardDialog.module.css";
import deletionStyles from "@/components/account/AccountDeletion.module.css";
import { WarningCircleIcon } from "@/icons/leafen";
import { GuideSettingsRow } from "@/components/GuideHelp";
import { workspaceDeletionDeletedRecords, workspaceDeletionPhaseKey } from "./workspaceSettingsOverviewModel";
import { styles as overviewStyles } from "./workspaceSettingsOverviewStyles";
import general from "./WorkspaceGeneral.module.css";
import type { useWorkspaceSettingsOverview } from "./useWorkspaceSettingsOverview";

type Overview = ReturnType<typeof useWorkspaceSettingsOverview>;

/**
 * 위험 구역's "워크스페이스 삭제하기": its
 * name and words, and a red-tinted button that opens the card where the
 * workspace's name confirms it. Leafen runs no service to hear why, so it
 * doesn't ask. A deletion under way shows
 * here instead. Its section's title is the caller's: 일반's, or the phone's
 * long screen,
 * which passes the account's row classes so it stands as the rows around it.
 */
export function WorkspaceDeleteRow({ session, workspace, workspaces, overview, classes = overviewStyles }: {
  session: Session;
  workspace: Workspace;
  workspaces: Workspace[];
  overview: Overview;
  classes?: Record<string, string>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const deleteConfirmId = useId();
  const titleId = useId();
  // The deletion window holds the workspace it was opened for from the name
  // typed to the end, though the settings move to another as it starts
  // (2026-11-11: it named the next workspace, and a failure left it open
  // asking to delete that one).
  const [deleteTarget, setDeleteTarget] = useState<{ id: string; name: string } | null>(null);
  // A legal hold that would refuse the deletion, said as the window opens
  // rather than after the name is typed.
  const [deleteHeld, setDeleteHeld] = useState(false);
  const openDelete = () => {
    overview.setDeleteWorkspaceConfirm("");
    overview.setDeleteWorkspaceError("");
    setDeleteHeld(false);
    setDeleteTarget({ id: workspace.id, name: workspace.name });
    api.readWorkspaceDeletionPreview(session, workspace.id).then((preview) => setDeleteHeld(preview.legalHold), () => undefined);
  };
  const activeDeletion = overview.workspaceDeletion?.workspaceId === workspace.id
    ? overview.workspaceDeletion
    : undefined;
  const targetDeletion = deleteTarget && overview.workspaceDeletion?.workspaceId === deleteTarget.id
    ? overview.workspaceDeletion
    : undefined;
  const closeDelete = () => setDeleteTarget(null);
  // The window stays, busy, until the server takes the deletion, and says why
  // if that fails (its button then goes on with that workspace); once taken
  // the person leaves the workspace and the window with the settings, while
  // the rest of the deletion goes on quietly
  // (useWorkspaceSettingsOverview).
  const deleteWindowShown = Boolean(deleteTarget) && targetDeletion?.status !== "completed";
  const deletionPaused = targetDeletion?.status === "retryable";
  const workspaceDeletionRunning = activeDeletion?.status === "deleting";
  const workspaceDeletionCanResume = activeDeletion?.status === "retryable";

  function submitDeleteWorkspace(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void (targetDeletion?.status === "retryable" ? overview.resumeWorkspaceDeletion() : overview.submitDeleteWorkspace());
  }

  return (
    <>
      <div className={classes.securityRow} aria-labelledby={titleId} data-workspace-danger>
        <div className={classes.securityInstruction}>
          <strong id={titleId}>{t("deleteWorkspace")}</strong>
          <span>{t("deleteWorkspaceDesc")}</span>
        </div>
        {activeDeletion ? (
          <div className={overviewStyles.deletionProgress} role="status" aria-label={t("deleteWorkspaceProgressAria")} aria-live="polite">
            <div className={overviewStyles.deletionProgressCopy}>
              <strong>{workspaceDeletionCanResume ? t("deletionPaused") : t("deletingWorkspaceTitle")}</strong>
              <span>{activeDeletion.error ?? t(workspaceDeletionPhaseKey(activeDeletion.result?.phase))}</span>
            </div>
            <span className={overviewStyles.deletionProgressCount}>
              {t("deletedRecordsCount", { count: workspaceDeletionDeletedRecords(activeDeletion.result) })}
            </span>
            {workspaceDeletionRunning ? <progress aria-label={t("deletingWorkspaceTitle")} /> : null}
            {workspaceDeletionCanResume ? (
              <button type="button" className={general.danger} disabled={overview.deleteWorkspaceBusy}
                onClick={() => void overview.resumeWorkspaceDeletion()}>{t("resumeWorkspaceDeletion")}</button>
            ) : null}
          </div>
        ) : (
          <button type="button" className={general.danger} disabled={!overview.canDeleteWorkspace}
            onClick={openDelete}>
            {t("deleteWorkspace")}
          </button>
        )}
      </div>
      {!overview.canDeleteWorkspace && !activeDeletion ? (
        <div className={general.message}>{workspaces.length <= 1 ? t("needAnotherWorkspace") : t("onlyAdminsDelete")}</div>
      ) : null}
      <GuideSettingsRow place="deleteWorkspace" words="deleteWorkspace" />
      {deleteWindowShown && deleteTarget ? (
        <AccountSecurityDialog title={t("deleteWorkspaceCardTitle")} busy={overview.deleteWorkspaceBusy} onClose={closeDelete}
          card={{ mark: <WarningCircleIcon size="card" />, tone: "danger", width: 420, words: t("deleteWorkspaceCardWords", { workspace: deleteTarget.name || t("untitledWorkspace") }) }}>
          <form onSubmit={submitDeleteWorkspace}>
            {/* Said where the name would go, as the account deletion window says its blockers. */}
            {deleteHeld ? <p className={deletionStyles.blocked} role="alert" data-workspace-delete-held>{t("settingsErrors:backend.legalHoldKeeps")}</p> : null}
            {deleteHeld || targetDeletion ? null : <div className={general.confirm}>
              <label htmlFor={deleteConfirmId}>{t("deleteWorkspaceConfirmLabel")}</label>
              <input
                id={deleteConfirmId}
                className={cardStyles.field}
                data-look="boxed"
                value={overview.deleteWorkspaceConfirm}
                autoComplete="off"
                spellCheck={false}
                placeholder={deleteTarget.name}
                disabled={overview.deleteWorkspaceBusy}
                onChange={(event) => {
                  overview.setDeleteWorkspaceConfirm(event.target.value);
                  if (overview.deleteWorkspaceError) overview.setDeleteWorkspaceError("");
                }}
              />
            </div>}
            {(targetDeletion?.error ?? overview.deleteWorkspaceError) ? <p className={cardStyles.error} role="alert">{targetDeletion?.error ?? overview.deleteWorkspaceError}</p> : null}
            <div className={`${cardStyles.stack} ${cardStyles.confirmStack}`}>
              <button type="submit" className={cardStyles.wide} data-kind="danger"
                disabled={overview.deleteWorkspaceBusy || deleteHeld || (!deletionPaused && !overview.deleteWorkspaceConfirmMatches)}>
                {overview.deleteWorkspaceBusy ? t("deleting") : deletionPaused ? t("resumeWorkspaceDeletion") : t("deleteWorkspaceCardConfirm")}
              </button>
              <button type="button" className={cardStyles.wide} data-kind="cancel" disabled={overview.deleteWorkspaceBusy}
                onClick={closeDelete}>{t("common:actions.cancel")}</button>
            </div>
          </form>
        </AccountSecurityDialog>
      ) : null}
    </>
  );
}
