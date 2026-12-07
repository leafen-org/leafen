import { useLayoutEffect } from "react";
import { useTranslation } from "react-i18next";
import { coverDocumentChrome } from "@/lib/documentChrome";
import styles from "../AuthGate.module.css";
import { LegalNotice } from "../LegalNotice";
import { AuthBrand } from "./AuthBrand";
import { SignInLanguage } from "./SignInLanguage";
import type { AuthGateStep } from "./authGateStep";
import type { ProviderChoiceOffer } from "./useProviderSignIn";

/**
 * The choice a sign-in provider's or the organization's SSO's sign-in asks
 * for when the address it proved is held, unproven, by an account here
 * (useProviderSignIn.ts): log in to that account once, or make a new account
 * with the address. Leafen's own screen — Notion proves every address it
 * keeps, so its sign-in never meets one — drawn on the sign-in card, each
 * way with the line that says what it does, only the ways the server gives.
 */
export function ProviderChoiceScreen({ offer, busy, inWindow = false, error, chooseAccount, chooseNewAccount, leave }: {
  offer: ProviderChoiceOffer;
  busy: boolean;
  inWindow?: boolean;
  /** The red line: what the last try said. */
  error: string;
  chooseAccount(): void;
  chooseNewAccount(): void;
  leave(): void;
}) {
  const { t } = useTranslation(["authGate"]);
  const { choice } = offer;
  const title = t("authGate:windowTitle.signin");
  useLayoutEffect(() => (inWindow ? undefined : coverDocumentChrome(title)), [inWindow, title]);
  const Screen = inWindow ? "div" : "main";
  return (
    <Screen className={inWindow ? styles.screenInWindow : styles.screen} data-auth-provider-choice>
      <section className={styles.panel} aria-busy={busy}>
        <AuthBrand line={null} />
        <div className={styles.form}>
          <div className={styles.notice}>
            <strong>{t("authGate:providerChoice.title")}</strong>
            <p>{t("authGate:providerChoice.body", { email: choice.email })}</p>
          </div>
          {error ? <p className={styles.error} role="alert" aria-live="assertive">{error}</p> : null}
          {choice.account ? (
            <>
              <button className={styles.primary} type="button" disabled={busy} autoFocus={!inWindow} onClick={chooseAccount}
                aria-describedby="auth-provider-choice-account" data-auth-provider-choice-account>
                {t("authGate:providerChoice.account")}
              </button>
              <p id="auth-provider-choice-account" className={`${styles.fieldHelp} ${styles.centered}`}>{t("authGate:providerChoice.accountHelp")}</p>
            </>
          ) : null}
          {choice.newAccount ? (
            <>
              <button className={choice.account ? styles.secondary : styles.primary} type="button" disabled={busy}
                autoFocus={!inWindow && !choice.account} onClick={chooseNewAccount}
                aria-describedby="auth-provider-choice-new" data-auth-provider-choice-new>
                {t("authGate:providerChoice.newAccount")}
              </button>
              <p id="auth-provider-choice-new" className={`${styles.fieldHelp} ${styles.centered}`}>{t("authGate:providerChoice.newAccountHelp")}</p>
            </>
          ) : null}
          <button className={styles.linkButton} type="button" disabled={busy} onClick={leave}>{t("authGate:back")}</button>
        </div>
        {inWindow ? null : <LegalNotice place="panel" />}
      </section>
      <SignInLanguage step="signin" inWindow={inWindow} wall={false} />
    </Screen>
  );
}

// The steps of a sign-in made on this screen, which joins the provider to
// the account: not the company's sign-in, which leaves the page, nor making
// an account.
const SIGN_IN_STEPS: ReadonlySet<AuthGateStep> = new Set<AuthGateStep>(["signin", "email", "device-code", "mfa", "agent", "password-reset-request"]);

/**
 * While "그 계정으로 로그인" waits for its sign-in (useProviderSignIn.ts),
 * the line saying which account to log in to and that the way just used
 * joins it stays under the brand on every step of that sign-in: the ways,
 * email and password, a signed-in device's code, the 2-step code, an
 * agent's approval and a reset asked for (2026-12-06: it went as the email
 * step opened).
 */
export function ProviderChoiceWaiting({ step, email }: { step: AuthGateStep; email: string }) {
  const { t } = useTranslation(["authGate"]);
  if (!email || !SIGN_IN_STEPS.has(step)) return null;
  return (
    <div className={styles.notice} role="status" aria-live="polite" data-auth-provider-choice-waiting>
      <p>{t("authGate:providerChoice.signInNotice", { email })}</p>
    </div>
  );
}
