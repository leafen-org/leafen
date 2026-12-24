import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AccountPasskeyState, PasskeyRegistrationBeginInput, PasskeyRegistrationFinishInput } from "@/authWire.generated";
import { authErrorCodes } from "@/authWire.generated";
import type { Session } from "@/types";
import { newId } from "@/lib/ids";
import { passkeyErrorMessage } from "@/lib/passkeyErrorMessage";
import { preparePasskeyRegistration } from "@/lib/passkeys";
import { errorField } from "@/lib/errorField";
import { companyProofRefusal, type CompanyProof } from "./CompanyLoginConfirm";

/** What proves it is the person, where adding a passkey asks for it (AccountPasskeyAddConfirm). */
export type PasskeyAddProof = Pick<PasskeyRegistrationBeginInput,
  "currentPassword" | "passkeyTicket" | "passkeyCredential" | "code" | "ssoTicket" | "ssoCode" | "ssoVerifier" | "mailTicket" | "mailCode">;

/** The refusals of what was given to prove it is the person, which the window that asked says itself. */
const PROOF_REFUSALS = new Set<string>([authErrorCodes.invalidCredentials, authErrorCodes.reauthRefused,
  authErrorCodes.reauthWayMissing, authErrorCodes.personCheckWait, authErrorCodes.passkeyAddConfirm,
  authErrorCodes.reauthSsoExpired, authErrorCodes.reauthSsoOtherAccount, authErrorCodes.reauthSsoFailed, authErrorCodes.reauthSsoOff,
  authErrorCodes.reauthMailExpired]);

export function useAccountPasskeys(session: Session) {
  const { t } = useTranslation(["workspaceSettingsDialog", "productErrors"]);
  const [state, setState] = useState<AccountPasskeyState | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // The server asks the account's password, a passkey or its company's login first (its passkey_add_check.go): the window that asks, open.
  const [confirming, setConfirming] = useState(false);
  const [confirmError, setConfirmError] = useState("");
  const [wrongPassword, setWrongPassword] = useState(false);
  const active = useRef(session);
  active.current = session;
  const context = `${session.user.id}\u0000${session.sessionId ?? session.token}`;
  const liveContext = useRef(context);
  liveContext.current = context;
  const generation = useRef(0);
  const controller = useRef<AbortController | null>(null);
  const pending = useRef<PasskeyRegistrationFinishInput | null>(null);
  const requestID = useRef("");

  const refresh = useCallback(async () => {
    const issued = ++generation.current;
    controller.current?.abort();
    const abort = new AbortController();
    controller.current = abort;
    pending.current = null;
    requestID.current = "";
    setBusy(true); setError("");
    try {
      const result = await api.readAccountPasskeys(active.current, abort.signal);
      if (issued === generation.current && liveContext.current === context) setState(result);
    } catch (failure) {
      if (!abort.signal.aborted && issued === generation.current && liveContext.current === context) setError(passkeyErrorMessage(failure, (key) => t(key), "accountPasskeys.read"));
    } finally {
      if (issued === generation.current && liveContext.current === context) setBusy(false);
    }
  }, [context, t]);

  useEffect(() => {
    setState(null); setConfirming(false); void refresh();
    return () => { generation.current += 1; controller.current?.abort(); pending.current = null; };
  }, [refresh]);

  async function perform(removeID?: string, proof?: PasskeyAddProof, refusal?: (cause: unknown) => string) {
    if (busy || !state) return false;
    const issued = ++generation.current;
    const abort = new AbortController();
    controller.current?.abort(); controller.current = abort;
    const current = () => !abort.signal.aborted && issued === generation.current && liveContext.current === context;
    setBusy(true); setError(""); setConfirmError(""); setWrongPassword(false);
    try {
      let result: AccountPasskeyState;
      if (removeID) {
        result = await api.removeAccountPasskey(active.current, { credentialId: removeID, baseRevision: state.revision }, abort.signal);
      } else {
        if (!pending.current) {
          requestID.current ||= newId();
          const begun = await api.beginPasskeyRegistration(active.current, { baseRevision: state.revision, requestId: requestID.current, ...proof }, abort.signal);
          if (!current()) return false;
          // Taken: the window that asked gives way to the browser's prompt.
          setConfirming(false);
          const made = await preparePasskeyRegistration(begun.ticket, begun.options, abort.signal);
          if (!current()) return false;
          pending.current = made;
        }
        result = await api.finishPasskeyRegistration(active.current, pending.current, abort.signal);
      }
      if (!current()) return false;
      setState(result); pending.current = null; requestID.current = "";
      return true;
    } catch (failure) {
      if (current()) {
        const code = errorField(failure, "code");
        if (!removeID && typeof code === "string" && PROOF_REFUSALS.has(code) && (proof || code === authErrorCodes.passkeyAddConfirm || code === authErrorCodes.reauthSsoOff)) {
          // Asked for, or refused: the window asks, and says why where something was given.
          setConfirming(true);
          const company = refusal ? refusal(failure) : proof?.ssoTicket || proof?.code ? companyProofRefusal(failure, active.current.user.email ?? "", t, proof as CompanyProof) : "";
          if (company) setConfirmError(company);
          else if (proof?.passkeyTicket) setConfirmError(passkeyErrorMessage(failure, (key) => t(key), "auth.passkey"));
          else if (code === authErrorCodes.invalidCredentials) { setConfirmError(t("productErrors:correctable.currentPassword")); setWrongPassword(true); }
          else if (proof) setConfirmError(passkeyErrorMessage(failure, (key) => t(key), "accountPasskeys.update"));
          return false;
        }
        setConfirming(false);
        if (code === authErrorCodes.passkeyConflict || code === authErrorCodes.passkeyInvalid) { pending.current = null; requestID.current = ""; }
        setError(passkeyErrorMessage(failure, (key) => t(key), "accountPasskeys.update"));
      }
      return false;
    } finally { if (issued === generation.current && liveContext.current === context) setBusy(false); }
  }

  return {
    state, busy, error, refresh,
    /** With what proves it is the person, and the words of the window that asked for its refusal. */
    add: (proof?: PasskeyAddProof, refusal?: (cause: unknown) => string) => perform(undefined, proof, refusal),
    remove: (id: string) => perform(id),
    clearError: () => setError(""),
    confirming, confirmError, wrongPassword,
    cancelConfirm: () => { setConfirming(false); setConfirmError(""); setWrongPassword(false); },
    clearConfirmError: () => { setConfirmError(""); setWrongPassword(false); },
  };
}
