import { type FormEvent, type MutableRefObject, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { useAccountSecurity } from "./useAccountSecurity";
import { PasswordIcon } from "@/icons/leafen";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { isPackagedClient } from "@/lib/packagedClient";
import type { Session } from "@/types";
import { AccountPasswordRemoval } from "./AccountPasswordRemoval";
import { AccountPasswordSetConfirm } from "./AccountPasswordSetConfirm";
import { companyMade } from "./CompanyLoginConfirm";
import { AccountSecurityDialog } from "./AccountSecurityDialog";
import cardStyles from "./AccountCardDialog.module.css";
import { styles } from "./accountSettingsStyles";

/**
 * The password, a backup sign-in:
 * an account whose person knows none sets one, with no current password and
 * no device signed out — first answering its passkey where it has one for
 * this address (AccountPasswordSetConfirm); one set is changed with it, or
 * removed with it or a passkey (AccountPasswordRemoval), leaving the
 * account to its devices. It signs in by the account's email, which the row
 * asks for where there is none.
 */
export function AccountPasswordSection({ session, security, onOpenChange, addPasskey, emailBelow = false }: {
  session: Session; security: ReturnType<typeof useAccountSecurity>; onOpenChange(open: boolean): void;
  /** The email's row comes later, under the account (a phone's preferences hold this row). */
  emailBelow?: boolean;
  /** The passkey row's add, which the card offers under its button. */
  addPasskey?: MutableRefObject<(() => void) | null>;
}) {
  const fieldId = useId();
  const { t } = useTranslation("workspaceSettingsDialog");
  const [open, setOpen] = useState<"" | "password" | "removal">("");
  const mainButton = useRef<HTMLButtonElement>(null);
  const errorId = useId();
  // The field a refusal is about, tied to the error line.
  const marked = (field: "current" | "new" | "confirm") => security.passwordInvalid === field && security.error
    ? { "aria-invalid": true, "aria-describedby": errorId } : {};
  // Whether one is set, from the account read; its row's buttons wait for that read.
  const set = security.snapshot?.passwordSet ?? true;
  const busy = security.busy === "password:change" || security.busy === "password:set";
  useEffect(() => () => { security.clearPasswordInput(); onOpenChange(false); }, []);
  // The app's window can't answer a passkey of the server's address: where the account has one, a
  // first password is set in the browser, and its window says so before anything is typed. An
  // account a company made is asked for that company's login, which comes back to the app.
  const app = isPackagedClient();
  const [appAsks, setAppAsks] = useState(false);
  const known = Boolean(security.snapshot);
  useEffect(() => {
    if (!app || set || !known) return undefined;
    const read = new AbortController();
    // Unread, the password is typed here and the server says whether it asks.
    void api.readAccountReauth(session, read.signal).then((ways) => setAppAsks(ways.passkey && !companyMade(ways)), () => undefined);
    return () => read.abort();
  }, [app, set, known]);
  function changeOpen(next: "" | "password" | "removal") {
    security.clearPasswordInput();
    setOpen(next); onOpenChange(next !== "");
    if (next === "password" && !set && appAsks) security.askSetConfirm();
  }
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (await (set ? security.changePassword() : security.setPassword())) changeOpen("");
  }
  // The button that opened it went with the password: the row's other one has the focus.
  function removed() {
    changeOpen("");
    giveFocusBack({ to: () => mainButton.current, keepScroll: true });
  }
  const title = set ? t("changePasswordButton") : t("setPasswordTitle");
  return <div className={styles.securityPanel} data-account-password={set ? "set" : "unset"}>
    <div className={styles.securityRow}>
      <div className={styles.securityInstruction}>
        <strong>{t("passwordTitle")}</strong>
        {/* Set or not, and its buttons, are the account read's: none until it is in. */}
        {security.snapshot ? <span>{set ? t("passwordDesc") : t("passwordUnsetDesc")}</span> : null}
        {!session.user.email ? <span data-password-needs-email>{t(emailBelow ? "passwordNeedsEmailBelow" : "passwordNeedsEmail")}</span> : null}
      </div>
      {security.snapshot ? <div className={styles.sectionActions}>
        {set ? <button className={styles.secondaryButton} disabled={Boolean(security.busy)} onClick={() => changeOpen("removal")}>{t("forgetPasswordButton")}</button> : null}
        <button ref={mainButton} className={styles.secondaryButton} disabled={Boolean(security.busy)} onClick={() => changeOpen("password")}>{set ? title : t("setPasswordButton")}</button>
      </div> : null}
    </div>
    {/* The password card: its mark, the rule as its words, the fields, one wide button and the passkey link; × closes it. */}
    {open === "password" && security.setConfirming ? <AccountPasswordSetConfirm session={session} security={security}
      onBack={() => { if (appAsks) changeOpen(""); else security.cancelSetConfirm(); }} onSet={() => changeOpen("")} /> : null}
    {open === "password" && !security.setConfirming ? <AccountSecurityDialog title={title} busy={busy} onClose={() => changeOpen("")}
      card={{ mark: <PasswordIcon size="card" />, words: <span data-password-rule>{t("passwordRule")}</span>, width: 350, closable: true }}>
      <form className={cardStyles.fields} onSubmit={(event) => void submit(event)}>
        {set ? <><label className={cardStyles.fieldName} htmlFor={`${fieldId}-current`}>{t("currentPassword")}</label>
          <input id={`${fieldId}-current`} className={cardStyles.field} type="password" autoComplete="current-password" placeholder={t("currentPassword")} {...marked("current")}
            value={security.passwordCurrent} onChange={(event) => security.setPasswordCurrent(event.target.value)} disabled={busy} /></> : null}
        <label className={cardStyles.fieldName} htmlFor={`${fieldId}-new`}>{t("newPasswordEnter")}</label>
        <input id={`${fieldId}-new`} className={cardStyles.field} type="password" autoComplete="new-password" placeholder={t("newPassword")} {...marked("new")}
          value={security.passwordNew} onChange={(event) => security.setPasswordNew(event.target.value)} disabled={busy} />
        <label className={cardStyles.fieldName} htmlFor={`${fieldId}-confirm`}>{t("confirmNewPassword")}</label>
        <input id={`${fieldId}-confirm`} className={cardStyles.field} type="password" autoComplete="new-password" placeholder={t("confirmPasswordPlaceholder")} {...marked("confirm")}
          value={security.passwordConfirm} onChange={(event) => security.setPasswordConfirm(event.target.value)} disabled={busy} />
        {security.error ? <p id={errorId} className={cardStyles.error} role="alert">{security.error}</p> : null}
        <div className={cardStyles.stack}>
          <button type="submit" className={cardStyles.wide} data-kind="primary" disabled={busy}>{title}</button>
          {addPasskey?.current ? <button type="button" className={cardStyles.wide} data-kind="quiet" disabled={busy}
            onClick={() => { const add = addPasskey.current; changeOpen(""); add?.(); }}>{t("passwordPasskeyHint")}</button> : null}
        </div>
      </form>
    </AccountSecurityDialog> : null}
    {open === "removal" ? <AccountPasswordRemoval session={session} security={security} onClose={() => changeOpen("")} onRemoved={removed} /> : null}
  </div>;
}
