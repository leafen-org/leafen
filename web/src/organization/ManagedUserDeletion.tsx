import { useState } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { askNextManagers } from "@/components/admin/askNextManagers";
import {
  previewManagedUserDeletion,
  restoreManagedUser,
  scheduleManagedUserDeletion,
  type ManagedUser,
  type ManagedUserDeletionPreview,
} from "./organizationManagedUsers";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import table from "@/components/settings/DeveloperSettings.module.css";
import styles from "@/components/settings/SettingsItemRows.module.css";
import { styles as settingsStyles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { activeDateLocale } from "@/lib/i18n";
import { joinSentences } from "@/lib/sentenceGap";
import { keptAccountBlockerWords, keptAccountWords, refusalKeeping } from "@/lib/accountKeepingWords";

// A deletion something keeps from going ahead since its preview was read is
// said by the preview read again (keptAccountBlockerWords).
const DELETION_BLOCKED = "LEAFEN_MANAGED_USER_DELETION_BLOCKED";

const ERROR_KEYS: Record<string, string> = {
  LEAFEN_MANAGED_USER_DELETION_CONFIRMATION: "managedUserDeleteConfirmMismatch",
  LEAFEN_MANAGED_USER_DELETION_STARTED: "managedUserDeletionStarted",
  LEAFEN_MANAGED_USER_PROTECTED: "managedUserProtected",
  LEAFEN_MANAGED_USER_HELD_ELSEWHERE: "managedUserHeldElsewhere",
};

/**
 * A managed user's deletion on their profile: permanent after a 30-day grace
 * period in which it may be
 * cancelled and the person restored. Before scheduling it the admin sees
 * which of the person's workspaces pass to the organization's owner and
 * which go with them, and types their email.
 */
export function ManagedUserDeletion({ session, organizationId, user, onChange, onNotice }: {
  session: Session;
  organizationId: string;
  user: ManagedUser;
  onChange: (user: ManagedUser) => void;
  onNotice: (notice: string) => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [preview, setPreview] = useState<ManagedUserDeletionPreview | null>(null);
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const name = user.name || user.email;

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (failure) {
      const key = failure instanceof LeafenApiError ? ERROR_KEYS[failure.code] : undefined, keeping = refusalKeeping(failure);
      setError(keeping ? keptAccountWords(keeping) : key ? t(key) : settingsErrorMessage(failure, t("managedUserActionFailed")));
    } finally {
      setBusy(false);
    }
  }

  if (user.deletionDueAt > 0) {
    const date = new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long" }).format(new Date(user.deletionDueAt));
    return (
      <>
        <div className={settingsStyles.securityRow} data-managed-user-deletion="scheduled">
          <div className={settingsStyles.securityInstruction}>
            <strong>{t("managedUserDeletionScheduled")}</strong>
            <span>{user.heldElsewhere
              ? joinSentences([t("managedUserDeletionScheduledDescription", { date }), t("managedUserHeldElsewhere")])
              : t("managedUserDeletionScheduledDescription", { date })}</span>
          </div>
          {user.heldElsewhere ? null : (
            <button type="button" className={settingsStyles.secondaryButton} disabled={busy} data-managed-user-restore
              onClick={() => void run(async () => {
                onChange(await restoreManagedUser(session, organizationId, user.id));
                onNotice(t("managedUserRestored", { name }));
              })}>
              {t("managedUserRestore")}
            </button>
          )}
        </div>
        {error ? <div className={settingsStyles.errorText} role="alert">{error}</div> : null}
      </>
    );
  }

  const blocked = preview !== null && preview.blocker !== "none";
  return (
    <>
      <div className={settingsStyles.securityRow} data-managed-user-deletion="none">
        <div className={settingsStyles.securityInstruction}>
          <strong>{t("managedUserDelete")}</strong>
          <span>{t("managedUserDeleteDescription")}</span>
        </div>
        {preview ? null : (
          <button type="button" className={settingsStyles.secondaryButton} disabled={busy} data-managed-user-delete
            onClick={() => void run(async () => {
              setEmail("");
              setPreview(await previewManagedUserDeletion(session, organizationId, user.id));
            })}>
            {t("managedUserDeleteButton")}
          </button>
        )}
      </div>
      {preview ? (
        <div className={styles.rowStack} data-managed-user-delete-confirm>
          {/* What keeps the account, in Server admin's words for it: a service named, with why and what it says. */}
          {blocked ? <span className={settingsStyles.errorText}>{keptAccountBlockerWords(preview)}</span> : (
            <span className={styles.empty}>
              {joinSentences([
                preview.transferred.length > 0 ? t("managedUserDeleteTransferred", { count: preview.transferred.length }) : "",
                preview.deleted.length > 0 ? t("managedUserDeleteDeleted", { count: preview.deleted.length }) : "",
              ]) || t("managedUserDeleteNoWorkspaces")}
            </span>
          )}
          <form className={styles.filters} onSubmit={(event) => {
            event.preventDefault();
            void run(async () => {
              // As a suspension asks (ManagedUserProfile): the account is off from now on.
              if (!await askNextManagers(session, { id: user.id, name })) return;
              try {
                onChange(await scheduleManagedUserDeletion(session, organizationId, user.id, email));
              } catch (failure) {
                if (!(failure instanceof LeafenApiError && failure.code === DELETION_BLOCKED)) throw failure;
                setPreview(await previewManagedUserDeletion(session, organizationId, user.id));
                return;
              }
              setPreview(null);
              onNotice(t("managedUserDeleted", { name }));
            });
          }}>
            <input className={styles.nameInput} type="email" value={email} disabled={blocked} placeholder={user.email}
              aria-label={t("managedUserDeleteConfirmLabel")} onChange={(event) => setEmail(event.target.value)} />
            <span className={table.actions}>
              <button type="submit" className={table.danger} data-managed-user-delete-submit
                disabled={busy || blocked || email.trim().toLowerCase() !== user.email.toLowerCase()}>
                {t("managedUserDeleteConfirm")}
              </button>
              <button type="button" className={table.secondary} onClick={() => setPreview(null)}>{t("managedUsersCancel")}</button>
            </span>
          </form>
        </div>
      ) : null}
      {error ? <div className={settingsStyles.errorText} role="alert">{error}</div> : null}
    </>
  );
}
