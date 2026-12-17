import { FormEvent, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { administratorErrorCodes, type AdministratorServerResetState } from "@/administratorWire.generated";
import { AccountSecurityDialog } from "@/components/account/AccountSecurityDialog";
import cardStyles from "@/components/account/AccountCardDialog.module.css";
import general from "@/components/settings/WorkspaceGeneral.module.css";
import { WarningCircleIcon } from "@/icons/leafen";
import { serverDisplayName } from "@/lib/serverName";
import { answerPasskeyPrompt } from "@/lib/passkeys";
import { passkeyErrorMessage } from "@/lib/passkeyErrorMessage";
import type { Session } from "@/types";
import { restoreMessage } from "./backupRestoreMessages";

/** What the owner proved it with: a password typed, or a passkey prompt answered. */
export type ServerResetProof = { password: string } | { passkeyTicket: string; passkeyCredential: Record<string, unknown> };

/**
 * The window the server's owner resets the server from, as a workspace's
 * deletion asks for its name: the account's password, or the prompt of a
 * passkey it has for this address — once one is given the other goes — then
 * the server's name as the screen shows it — its alias in the reader's language goes to the server as
 * the alias itself. An account with neither a password nor a passkey, as the
 * server says (nameOnly), types the name alone; one whose passkeys were all
 * made at another address (passkeyElsewhere) is told so, with how to go on.
 * The reset backs the server up first, which the window stays busy for.
 */
export function ServerResetDialog({ session, state, busy, error, onEdit, onClose, onConfirm }: {
  session: Session;
  state: AdministratorServerResetState;
  busy: boolean;
  /** Why the reset was refused or stopped, here where it shows, until a field changes. */
  error: string;
  onEdit(): void;
  onClose(): void;
  onConfirm(name: string, proof: ServerResetProof): void;
}) {
  const { t } = useTranslation(["serverConsole", "workspaceSettingsDialog", "common"]);
  const nameId = useId();
  const passwordId = useId();
  const [typed, setTyped] = useState("");
  const [password, setPassword] = useState("");
  const [passkey, setPasskey] = useState<{ passkeyTicket: string; passkeyCredential: Record<string, unknown> } | null>(null);
  const [asking, setAsking] = useState(false);
  const [passkeyError, setPasskeyError] = useState("");
  const promptAbort = useRef<AbortController | null>(null);
  useEffect(() => () => promptAbort.current?.abort(), []);
  const shown = serverDisplayName({ name: state.name, alias: state.alias });
  const matches = typed.trim() !== "" && (typed.trim() === shown || (!state.name && typed.trim().toLowerCase() === state.alias.toLowerCase()));
  // Either way the account has proves it: its password typed, or its passkey's prompt answered;
  // an account with neither, the name alone.
  const nameOnly = state.nameOnly === true;
  const proved = nameOnly || (state.password && password !== "") || passkey !== null;
  const none = !nameOnly && !state.password && !state.passkey;
  const elsewhere = state.passkeyElsewhere === true;

  async function askPasskey() {
    promptAbort.current?.abort();
    const controller = new AbortController();
    promptAbort.current = controller;
    setAsking(true);
    setPasskeyError("");
    try {
      const begun = await api.beginServerResetPasskey(session, controller.signal);
      const credential = await answerPasskeyPrompt(begun.options, controller.signal);
      setPasskey({ passkeyTicket: begun.ticket, passkeyCredential: credential });
    } catch (cause) {
      if (!controller.signal.aborted) {
        setPasskeyError(passkeyErrorMessage(cause, (key) => t(`workspaceSettingsDialog:${key}`), "auth.passkey"));
      }
    } finally {
      if (promptAbort.current === controller) setAsking(false);
    }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!matches || !proved || busy) return;
    // The alias as the screen shows it in another language is the alias itself.
    const name = !state.name && typed.trim() === shown ? state.alias : typed.trim();
    onConfirm(name, passkey ?? { password });
  }

  return (
    <AccountSecurityDialog title={t("reset.dialogTitle")} busy={busy} onClose={onClose}
      card={{ mark: <WarningCircleIcon size="card" />, tone: "danger", width: 420, words: t("reset.dialogWords", { server: shown }) }}>
      <form onSubmit={submit} data-server-reset-dialog>
        {none ? <p className={cardStyles.error} role="alert" data-server-reset-no-proof>{t(elsewhere ? "reset.passkeyElsewhere" : "reset.noProof")}</p> : (<>
          {state.password && !passkey ? (
            <div className={general.confirm}>
              <label htmlFor={passwordId}>{t("reset.passwordLabel")}</label>
              <input id={passwordId} className={cardStyles.field} data-look="boxed" type="password" value={password}
                autoComplete="current-password" disabled={busy} data-server-reset-password
                onChange={(event) => { setPassword(event.target.value); onEdit(); }} />
            </div>
          ) : null}
          {state.passkey && !(state.password && password !== "") ? (
            <div className={general.confirm}>
              <label>{passkey ? t("reset.passkeyDone") : t("reset.passkeyLabel")}</label>
              {passkey ? null : (
                <button type="button" className={cardStyles.wide} data-kind="cancel" disabled={busy || asking}
                  onClick={() => void askPasskey()} data-server-reset-passkey>
                  {asking ? t("reset.passkeyAsking") : t("reset.passkeyAction")}
                </button>
              )}
              {passkeyError ? <p className={cardStyles.error} role="alert">{passkeyError}</p> : null}
            </div>
          ) : null}
          <div className={general.confirm}>
            <label htmlFor={nameId}>{t("reset.nameLabel")}</label>
            <input id={nameId} className={cardStyles.field} data-look="boxed" value={typed} autoComplete="off" spellCheck={false}
              placeholder={shown} disabled={busy} data-server-reset-name onChange={(event) => { setTyped(event.target.value); onEdit(); }} />
          </div>
        </>)}
        {error ? <p className={cardStyles.error} role="alert" data-server-reset-error>{error}</p> : null}
        <div className={`${cardStyles.stack} ${cardStyles.confirmStack}`}>
          <button type="submit" className={cardStyles.wide} data-kind="danger" disabled={busy || none || !matches || !proved}
            data-server-reset-confirm>
            {busy ? t("reset.backingUp") : t("reset.confirm")}
          </button>
          <button type="button" className={cardStyles.wide} data-kind="cancel" disabled={busy} onClick={onClose}>
            {t("common:actions.cancel")}
          </button>
        </div>
      </form>
    </AccountSecurityDialog>
  );
}

/** Why a reset was refused or its backup stopped, in the reset's words where it has its own. */
export function serverResetMessage(error: unknown, target: string, t: (key: string, options?: Record<string, unknown>) => string) {
  if (error instanceof LeafenApiError) {
    if (error.code === administratorErrorCodes.serverResetNameMismatch) return t("reset.nameMismatch");
    if (error.code === administratorErrorCodes.serverResetConfirmRefused) return t("reset.proofRefused");
    if (error.code === administratorErrorCodes.serverResetConfirmMissing) return t("reset.noProof");
    if (error.code === administratorErrorCodes.serverResetPasskeyElsewhere) return t("reset.passkeyElsewhere");
    if (error.code === administratorErrorCodes.administratorServerOwnerOnly) return t("reset.ownerOnly");
    if (error.code === administratorErrorCodes.scheduledBackupNoSpace) return t("reset.noSpace");
  }
  return restoreMessage(error, target, t);
}
