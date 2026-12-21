import { useTranslation } from "react-i18next";
import styles from "../AuthGate.module.css";

/**
 * What the email sign-in says over its fields: how it stands, and, where the
 * invitation's address is one an account here uses without having proven it,
 * the way in for someone whose account that isn't (`joinAsNew`) — a new
 * account, with what the invitation gives, without the address
 * (invited_address_said.go). Most often the account is the person's own,
 * opened where they aren't logged in, so logging in comes first.
 */
export function SignInStandsNotice({ notice, busy, joinAsNew }: { notice: string; busy: boolean; joinAsNew?: () => void }) {
  const { t } = useTranslation("authGate");
  if (!notice) return null;
  return (
    <>
      <div className={styles.notice} role="status" aria-live="polite"><p>{notice}</p></div>
      {joinAsNew ? (
        <button className={styles.linkButton} type="button" onClick={joinAsNew} disabled={busy} data-invitation-join-as-new>
          {t("authGate:invitationJoinAsNew")}
        </button>
      ) : null}
    </>
  );
}
