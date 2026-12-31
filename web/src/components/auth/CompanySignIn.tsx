import { type FormEvent, type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { enterpriseSAMLErrorCodes } from "@/enterpriseSAMLWire.generated";
import { signInThroughApp } from "@/lib/appSignIn";
import { completeAuthenticationOnce } from "@/lib/authCompletionService";
import { authProviderService } from "@/lib/authProviderService";
import { authWords, type AuthLine, type AuthText } from "@/lib/authLine";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { leaveForSignInProvider } from "@/lib/reauthReturnPath";
import { signInThroughBrowserRound } from "./authGateRounds";
import type { ProviderResult, ProviderReturn } from "./useProviderSignIn";
import styles from "../AuthGate.module.css";

/** A company's sign-in: its SSO connection, and its OIDC login's id when it signs in with OpenID Connect rather than SAML. */
export type CompanyLogin = { connectionId: string; provider?: string };

/** Whether the sign-in screen has "회사 계정으로 로그인", and whether a connection it leads to takes single sign-on only, which puts it first. */
export type CompanySignInOffer = "" | "offered" | "ssoOnly";

export function companySignInOffer(config: { companySignIn?: boolean; companySSOOnly?: boolean }): CompanySignInOffer {
  if (!config.companySignIn) return "";
  return config.companySSOOnly ? "ssoOnly" : "offered";
}

/**
 * An organization's SSO in the packaged app, on its own server as on another:
 * the app's page is no page of the server's to come back to, so the sign-in
 * opens in the system's browser and comes back to the app (appSignIn.ts), the
 * screen usable meanwhile — a sign-in that left the app's window for the
 * server's left the app waiting on a sign-in it never got. It starts at the
 * connection an address found, or the organization a sign-in link names: the
 * server's SAML start takes either. A connection that signs in with OpenID
 * Connect goes and comes back as the server's other sign-in providers do.
 */
export function companySignInThroughApp({ connectionId, provider }: CompanyLogin, round: {
  setBusy(value: boolean): void;
  setNotice(value: AuthText): void;
  finish(result: ProviderResult, from: ProviderReturn): Promise<void>;
  /** A failure, with the sign-in it brought back: one at the sign-in limit keeps it for the choice to end the oldest. */
  fail(caught: unknown, from: ProviderReturn): void;
}) {
  round.setNotice(authWords("authGate:finishInBrowser"));
  let from: ProviderReturn = { saml: !provider, code: "" };
  return signInThroughBrowserRound({
    open: () => (provider ? signInThroughApp(authProviderService.startURL(provider))
      : signInThroughApp(api.authSAMLStartURL(connectionId, "/"), "samlCompletion")),
    exchange: (code, verifier) => {
      from = { saml: !provider, code, verifier };
      if (provider) return completeAuthenticationOnce(`oauth:${code}`, () => authProviderService.exchange(code, verifier));
      return completeAuthenticationOnce(`saml:${code}`, () => api.exchangeSAMLCompletion(code, verifier) as Promise<ProviderResult>);
    },
    finish: (result) => { round.setNotice(""); return round.finish(result, from); },
    setBusy: round.setBusy, setNotice: round.setNotice, fail: (caught) => round.fail(caught, from),
  });
}

/**
 * "회사 계정으로 로그인": a work email's
 * domain finds the
 * organization whose SAML or OIDC sign-in it starts. An address with none gets one
 * line, whatever domains the server has (organization/enterprise_saml_find.go).
 * The packaged app signs in in the system's browser, as with the server's
 * other sign-in providers (companySignInThroughApp).
 */
export function useCompanySignIn(options: {
  /** The packaged app's page, which signs in through the system's browser. */
  inApp: boolean;
  setBusy(value: boolean): void;
  setError(value: AuthText): void;
  setNotice(value: AuthText): void;
  /** Its sign-in come back: a session, or the choice it asks for first (useProviderSignIn.ts). */
  finish(result: ProviderResult, from: ProviderReturn): Promise<void>;
  /** A sign-in at the account's sign-in limit, offered the choice to end the oldest one (useProviderSignIn.ts). */
  held(caught: unknown, from: ProviderReturn): boolean;
  failure(caught: unknown): AuthLine;
  /** Opens this step. */
  open(): void;
}) {
  const [email, setEmail] = useState("");
  const [reason, setReason] = useState("");

  /**
   * A password sign-in the person's organization refuses for single sign-on
   * goes on here with the address kept: one press of 계속 left, no address typed again.
   */
  function takeOver(caught: unknown, address: string) {
    if (!(caught instanceof LeafenApiError) || caught.code !== enterpriseSAMLErrorCodes.required) return false;
    options.open();
    setEmail(address.trim());
    setReason("organizationSSO");
    return true;
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!event.currentTarget.checkValidity()) {
      options.setError(authWords("authGate:enterValidEmail"));
      return;
    }
    options.setError("");
    options.setBusy(true);
    let login: CompanyLogin;
    try {
      login = await api.findCompanySignIn(email.trim());
    } catch (caught) {
      options.setBusy(false);
      // No company login for the address says so and whom to ask, as the sign-in page does (lib/productErrorSAMLClass.ts).
      options.setError(options.failure(caught));
      return;
    }
    if (!options.inApp) {
      // Sign-in comes back to this page's server: the way back is a path
      // (organization/enterprise_saml_protocol.go validateSAMLRelayState),
      // and the place this screen shows is kept for it (reauthReturnPath.ts).
      leaveForSignInProvider(login.provider ? authProviderService.startURL(login.provider)
        : api.authSAMLStartURL(login.connectionId, "/auth/saml/callback"), () => options.setBusy(false));
      return;
    }
    options.setBusy(false);
    await companySignInThroughApp(login, {
      setBusy: options.setBusy, setNotice: options.setNotice, finish: options.finish,
      fail: (caught, from) => { if (!options.held(caught, from)) options.setError(options.failure(caught)); },
    });
  }

  return { email, setEmail, submit, takeOver, reason, setReason };
}

export function CompanySignInStep({ busy, email, setEmail, submit, back, rejection, reason, capacity }: {
  busy: boolean;
  /** At the account's sign-in limit, the choice to end the oldest sign-in, in place of 계속 (SessionCapacityOffer). */
  capacity?: ReactNode;
  /** Why a password sign-in came here: said in place of the step's hint. */
  reason?: string;
  email: string;
  setEmail(value: string): void;
  submit(event: FormEvent<HTMLFormElement>): void;
  back(): void;
  /** The field's mark when the sign-in screen's red line is about it. */
  rejection: { "aria-invalid"?: true; "aria-describedby"?: string };
}) {
  const { t } = useTranslation(["authGate", "productErrors"]);
  return (
    <form className={styles.form} noValidate onSubmit={submit} data-auth-company>
      <div className={styles.notice}>
        <strong>{t("signInWithCompany")}</strong>
        <p data-auth-company-reason={reason || undefined}>{reason ? t(`productErrors:correctable.${reason}`) : t("companyHint")}</p>
      </div>
      <label className={styles.label} htmlFor="auth-company-email">{t("companyEmailLabel")}</label>
      <input
        id="auth-company-email"
        className={styles.input}
        type="email"
        autoComplete="email"
        value={email}
        onChange={(event) => setEmail(event.target.value)}
        placeholder="name@company.com"
        disabled={busy}
        autoFocus={fieldFocusOnOpen()}
        required
        {...rejection}
      />
      {capacity ?? <button className={styles.primary} type="submit" disabled={busy || !email.trim()}>{t("continue")}</button>}
      <button className={styles.linkButton} type="button" onClick={back} disabled={busy}>{t("back")}</button>
    </form>
  );
}
