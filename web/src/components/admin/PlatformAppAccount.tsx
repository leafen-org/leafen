import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ownWords } from "@/lib/textDirection";
import type { PlatformAccount } from "./platformAppsApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";

/**
 * An account of an app's own at a mail server, which the administrator gives
 * once for the app: Leafen logs in with it, and the app never sees it. Its
 * fields are the app's (docs/platform-apps.md "Credentials"), empty again once
 * saved; one given says so, and can be cleared.
 */
export function PlatformAppAccount({ account, busy, onSave }: {
  account: PlatformAccount;
  busy: boolean;
  /** Saves what was typed, or with nothing takes the account back. */
  onSave(values?: Record<string, string>): Promise<boolean>;
}) {
  const { t } = useTranslation("serverConsole");
  const [values, setValues] = useState<Record<string, string>>({});
  return (
    <form className={styles.secretRow} data-platform-app-account={account.key}
      onSubmit={(event) => { event.preventDefault(); void onSave(values).then((saved) => { if (saved) setValues({}); }); }}>
      <span className={styles.secretName}>
        <strong {...ownWords()}>{account.name}</strong>
        <span>{account.given ? t("apps.platform.accountGiven") : t(account.idle ? "apps.platform.givenIdle" : "apps.secrets.empty")}</span>
        {account.help ? <span {...ownWords()}>{account.help}</span> : null}
        {account.unread ? <span className={styles.unreadable}>{t("apps.secrets.needsEntry")}</span> : null}
      </span>
      <span className={own.fields}>{account.fields.map((field) => (
        <input key={field.key} type={field.secret ? "password" : "text"} autoComplete="off" spellCheck={false} disabled={busy} value={values[field.key] ?? ""}
          aria-label={`${account.name} · ${field.name}`} placeholder={field.name}
          onChange={(event) => setValues((current) => ({ ...current, [field.key]: event.target.value }))} />
      ))}</span>
      <button type="submit" className={styles.primary} disabled={busy || account.fields.some((field) => !values[field.key])}>{t("apps.secrets.save")}</button>
      <button type="button" className={styles.secondary} disabled={busy || !account.given}
        aria-hidden={!account.given || undefined} tabIndex={account.given ? undefined : -1} style={account.given ? undefined : { visibility: "hidden" }}
        onClick={() => void onSave()}>{t("apps.secrets.clear")}</button>
    </form>
  );
}
