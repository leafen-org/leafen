import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { api } from "@/api";
import { authErrorCodes, type AccountReauthState } from "@/authWire.generated";
import { errorField } from "@/lib/errorField";
import { isPackagedClient } from "@/lib/packagedClient";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import type { Session } from "@/types";
import { companyLoginRoad, type CompanyLoginAnswer } from "../../../../shared-web/src/companyLogin";
import cardStyles from "./AccountCardDialog.module.css";
import { companyProofRefusal } from "./CompanyLoginConfirm";
import { useLoginAgain } from "./useLoginAgain";

/** What the person gave to go back the way they came: the login gone through again, a 2-step code, or a code mailed to them. */
export type WayInProof = CompanyLoginAnswer | { code: string } | { mailTicket: string; mailCode: string };

type WayIn = NonNullable<AccountReauthState["wayIn"]>;

/** Why it didn't confirm it's the person, "" where the refusal is about something else. */
function refusalWords(cause: unknown, email: string, t: TFunction, proof: WayInProof | null, google: boolean): string {
  const code = errorField(cause, "code");
  if (proof && "mailTicket" in proof) {
    if (code === authErrorCodes.reauthRefused) return t("workspaceSettingsDialog:wayIn.mailWrong");
    if (code === authErrorCodes.reauthMailExpired) return t("workspaceSettingsDialog:wayIn.mailExpired");
    return companyProofRefusal(cause, email, t, null);
  }
  return companyProofRefusal(cause, email, t, proof, google && !(proof && "code" in proof));
}

/**
 * The part of a window that asks someone whose account has neither a password
 * nor a passkey here to go back the way they came, before its first one is
 * added (the server's person_check_way_back.go): the login it comes in by, a
 * 2-step code from before this login, and last a code mailed to its address,
 * whichever of them it has. `between` is what the window asks for before the
 * mail besides, a passkey. What came is `onProof`'s to send, with the words
 * for its refusal; why it was refused comes back in `refused` until something
 * is tried anew (`onEdit`). Where a way comes to nothing it says what else
 * there is to do — and to log out and in again only where the login that lets
 * the person back in is one they have and that hasn't just failed them here.
 */
export function WayInConfirm({ session, action, wayIn, origin, adds, busy, refused, between, onEdit, onProof }: {
  session: Session; action: string; wayIn: WayIn;
  /** The one address of the server the login comes back to. */
  origin?: string;
  /** Whether what waits is a passkey added, not a password set. */
  adds: boolean;
  busy: boolean; refused: string; between?: ReactNode;
  onEdit(): void;
  onProof(proof: WayInProof, refusal: (cause: unknown) => string): Promise<unknown>;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const fieldId = useId();
  const email = session.user.email ?? "";
  const google = wayIn.login === "google";
  const [code, setCode] = useState("");
  const [mailCode, setMailCode] = useState("");
  const [ticket, setTicket] = useState("");
  const [sending, setSending] = useState(false);
  const [unsent, setUnsent] = useState("");
  // Which way the last refusal is about, whose field and words it stands by.
  const [last, setLast] = useState<"login" | "code" | "mail" | "">("");
  const mailField = useRef<HTMLInputElement>(null);
  const asked = useRef<AbortController | null>(null);
  // A login that failed here once may not let its person back in: they aren't told to log out.
  const [loginFailedHere, setLoginFailedHere] = useState(false);
  useEffect(() => () => asked.current?.abort(), []);
  useEffect(() => { if (ticket) mailField.current?.focus(); }, [ticket]);
  const give = (way: "login" | "code" | "mail", proof: WayInProof) => {
    setLast(way);
    return onProof(proof, (cause) => refusalWords(cause, email, t, proof, google));
  };
  const login = useLoginAgain({ session, action, onEdit, onProof: (proof) => give("login", proof), says: (ended) =>
    ended === "blocked" ? t("companyConfirm.blocked") : ended === "left" ? t("wayIn.loginLeft")
      : refusalWords(ended.cause, email, t, null, google) || productErrorMessage(ended.cause, "accountSecurity.password") });
  const elsewhere = !isPackagedClient() && companyLoginRoad() !== "app" && wayIn.login && origin && origin !== window.location.origin ? origin : "";

  async function sendMail() {
    login.stop();
    asked.current?.abort();
    const sent = new AbortController();
    asked.current = sent;
    setLast("mail");
    setUnsent("");
    setMailCode("");
    setSending(true);
    try {
      const begun = await api.sendAccountReauthMail(session, action, sent.signal);
      if (sent.signal.aborted) return;
      setTicket(begun.ticket);
      mailField.current?.focus();
    } catch (cause) {
      if (sent.signal.aborted) return;
      setTicket("");
      const why = errorField(cause, "code");
      setUnsent(why === authErrorCodes.emailDeliveryFailed ? t("wayIn.mailUnsent") : why === authErrorCodes.accountEmailCodesLimited ? t("wayIn.mailLimited")
        : productErrorMessage(cause, "accountSecurity.password"));
    } finally {
      if (asked.current === sent) setSending(false);
    }
  }

  function byCode(event: FormEvent) {
    event.preventDefault();
    login.stop();
    void give("code", { code: code.trim() });
  }

  function byMail(event: FormEvent) {
    event.preventDefault();
    login.stop();
    void give("mail", { mailTicket: ticket, mailCode: mailCode.trim() });
  }

  const loginError = login.ended || (last === "login" ? refused : "");
  const codeError = last === "code" ? refused : "";
  const mailError = unsent || (last === "mail" ? refused : "");
  const line = (way: string, words: string) => words ? <p id={`${fieldId}-${way}`} className={cardStyles.error} role="alert">{words}</p> : null;
  const mailed = Boolean(ticket || unsent);
  const loginFailed = Boolean(loginError && login.tried);
  useEffect(() => { if (loginFailed) setLoginFailedHere(true); }, [loginFailed]);
  // Nothing else stands beside the authenticator, which may be lost: said before it is tried.
  const codeAlone = Boolean(wayIn.code) && !wayIn.login && !wayIn.mail;
  // What an administrator does about a way that doesn't work; anyone else asks one.
  const stuck = !(loginFailed || codeError || mailed || codeAlone) ? "" : !wayIn.administrator ? t(codeAlone ? "wayIn.stuckCode" : "wayIn.stuck")
    : mailed ? t("wayIn.stuckAdministratorMail") : loginFailed ? t(google ? "wayIn.stuckAdministratorGoogle" : "companyConfirm.stuckAdministrator") : t("wayIn.stuckAdministrator");
  const others = Boolean(wayIn.login && !elsewhere) || Boolean(wayIn.code) || Boolean(between);
  const loginWord = google ? t(adds ? "wayIn.googleAdd" : "wayIn.googleSet") : t(adds ? "companyConfirm.add" : "companyConfirm.set");
  const codeWord = t(adds ? "companyConfirm.codeAdd" : "companyConfirm.codeSet");
  return <>
    {elsewhere ? <p className={cardStyles.hint}>{t(google ? "wayIn.googleElsewhere" : "companyConfirm.elsewhere", { origin: elsewhere })}</p> : null}
    {line("login", loginError)}
    {wayIn.login && !elsewhere ? <button type="button" className={cardStyles.wide} data-kind={ticket ? "cancel" : "primary"} disabled={busy || login.asking}
      data-way-in-login={wayIn.login} onClick={login.begin}>{login.asking ? t(google ? "wayIn.googleWaiting" : "companyConfirm.waiting") : loginWord}</button> : null}
    {wayIn.code ? <form className={cardStyles.typed} onSubmit={byCode} data-way-in-code>
      <label className={cardStyles.fieldName} htmlFor={`${fieldId}-typed`}>{t("companyConfirm.code")}</label>
      <input id={`${fieldId}-typed`} className={cardStyles.field} type="text" inputMode="numeric" autoComplete="one-time-code" maxLength={8} disabled={busy}
        value={code} aria-invalid={codeError ? true : undefined} aria-describedby={`${fieldId}-code`}
        onChange={(event) => { login.anew(); setCode(event.target.value); }} />
      {line("code", codeError)}
      <div className={cardStyles.stack}>
        <button type="submit" className={cardStyles.wide} data-kind={wayIn.login || ticket ? "cancel" : "primary"} disabled={busy || !code.trim()}>{codeWord}</button>
      </div>
    </form> : null}
    {between}
    {wayIn.mail && ticket ? <form className={cardStyles.typed} onSubmit={byMail} data-way-in-mail="sent">
      <label className={cardStyles.fieldName} htmlFor={`${fieldId}-mailed`}>{t("wayIn.mailCode", { mail: wayIn.mail })}</label>
      <input id={`${fieldId}-mailed`} ref={mailField} className={cardStyles.field} type="text" autoComplete="one-time-code" autoCapitalize="none" spellCheck={false}
        maxLength={12} disabled={busy} value={mailCode} aria-invalid={mailError ? true : undefined} aria-describedby={`${fieldId}-mail`}
        onChange={(event) => { login.anew(); setMailCode(event.target.value); }} />
      {line("mail", mailError)}
      <div className={cardStyles.stack}>
        <button type="submit" className={cardStyles.wide} data-kind="primary" disabled={busy || sending || !mailCode.trim()}>{codeWord}</button>
      </div>
    </form> : line("mail", mailError)}
    {wayIn.mail ? <button type="button" className={cardStyles.wide} data-kind={ticket ? "quiet" : others ? "cancel" : "primary"} disabled={busy || sending}
      data-way-in-mail-send onClick={() => void sendMail()}>{t(sending ? "wayIn.mailSending" : ticket ? "wayIn.mailAgain" : "wayIn.mailSend")}</button> : null}
    {unsent && wayIn.login && !loginFailedHere ? <p className={cardStyles.hint} data-way-in-log-in-again>{t(google ? "wayIn.logInAgainGoogle" : "wayIn.logInAgainCompany")}</p> : null}
    {stuck ? <p className={cardStyles.hint} data-way-in-stuck>{ticket && !unsent ? `${t("wayIn.mailNotThere")} ${stuck}` : stuck}</p> : null}
  </>;
}
