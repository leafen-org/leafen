import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import { ownWords } from "@/lib/textDirection";
import type { AdministratorAccountCleanup, AdministratorAccountTransferAssignment, AdministratorManagedAccount } from "../../administratorWire.generated";
import styles from "./AdministratorSettingsPage.module.css";
import { administratorUserStyles as userStyles } from "./administratorUserManagementStyles";

/**
 * The deletion of an account that owns something, in Settings › Server ›
 * Users: who takes over each, chosen before anything happens to it. It can be
 * canceled until the first is handed on
 * (internal/app/administrator_account_cleanup_begin.go).
 */
export function AdministratorAccountCleanupPanel({ cleanup, label, locked, accounts, successors, busy, onSuccessor, onLoadMore, onCommit, onCancel, onRetry }: {
  cleanup: AdministratorAccountCleanup;
  /** The account being deleted, named beside the panel's title. */
  label: string;
  /** Its person can't log in any more: it was deleted by an older server before the new owners were chosen, or its handing on failed. */
  locked: boolean;
  accounts: AdministratorManagedAccount[];
  successors: Record<string, string>;
  busy: boolean;
  onSuccessor: (key: string, value: string) => void;
  onLoadMore: () => void;
  onCommit: () => void;
  onCancel: () => void;
  onRetry: () => void;
}) {
  const { t } = useTranslation("common");
  const { t: tc } = useTranslation("serverConsole");
  const waiting = cleanup.status === "waiting";
  // Every owner chosen, none of them left on a page not yet read.
  const chosen = !cleanup.nextCursor && cleanup.assignments.every((assignment) => (
    assignment.status === "completed" || successors[assignmentKey(assignment)] || assignment.successorUserId
  ));
  return <div className={userStyles.cleanup} aria-label={tc("users.cleanupLabel")}>
    <div className={userStyles.cleanupHeader}>
      <strong>{`${tc(waiting ? "users.cleanupTitle" : "users.delete")}${label ? ` · ${label}` : ""}`}</strong>
      <span>{waiting ? tc("users.cleanupChooseNote") : `${tc(`users.cleanupPhase_${cleanup.phase}`, { defaultValue: cleanup.phase })} · ${cleanup.processedItems}/${cleanup.totalItems}`}</span>
    </div>
    <p className={userStyles.cleanupNote}>{tc(!cleanup.cancelable ? "users.cleanupFinalNote" : locked ? "users.cleanupLockedNote" : "users.cleanupUnlockedNote")}</p>
    {cleanup.assignments.map((assignment) => <label key={assignmentKey(assignment)} className={userStyles.assignment}>
      <span><strong {...ownWords()}>{assignment.resourceName}</strong><small>{assignment.resourceType === "workspace" ? tc("users.resourceWorkspace") : tc("users.resourceOrganization")}</small></span>
      <AppSelect aria-label={assignment.resourceName} className={userStyles.memberSelect}
        value={successors[assignmentKey(assignment)] ?? assignment.successorUserId ?? ""}
        disabled={busy || assignment.status === "completed"}
        onChange={(event) => onSuccessor(assignmentKey(assignment), event.target.value)}>
        <option value="">{tc("users.chooseOwner")}</option>
        {accounts.map((account) => {
          // Name and email, each once: email is optional, so a person without
          // one shows the name alone and one without a name the email alone.
          // Anyone may take an organization, one who owns others too.
          const words = [account.name || account.email, account.name && account.email];
          return <option key={account.id} value={account.id}>{words.filter(Boolean).join(" · ")}</option>;
        })}
      </AppSelect>
    </label>)}
    <div className={userStyles.cleanupActions}>
      {cleanup.nextCursor ? <button type="button" className={styles.secondaryButton} onClick={onLoadMore} disabled={busy}>{tc("users.moreResources")}</button> : null}
      {cleanup.cancelable ? <button type="button" className={styles.secondaryButton} onClick={onCancel} disabled={busy} data-administrator-cleanup-cancel>{t("actions.cancel")}</button> : null}
      {waiting ? <button type="button" className={styles.primaryButton} onClick={onCommit} disabled={busy || !chosen}>{tc("users.transferAndDelete")}</button> : null}
      {cleanup.status === "failed" ? <button type="button" className={styles.primaryButton} onClick={onRetry} disabled={busy}>{tc("users.retryCleanup")}</button> : null}
    </div>
  </div>;
}

export function assignmentKey(assignment: Pick<AdministratorAccountTransferAssignment, "resourceType" | "resourceId">) {
  return `${assignment.resourceType}:${assignment.resourceId}`;
}

export function mergeAssignments(current: AdministratorAccountTransferAssignment[], incoming: AdministratorAccountTransferAssignment[]) {
  const values = new Map(current.map((assignment) => [assignmentKey(assignment), assignment]));
  for (const assignment of incoming) values.set(assignmentKey(assignment), assignment);
  return Array.from(values.values());
}
