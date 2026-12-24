import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AccountPasswordSetInput } from "@/authWire.generated";
import { accountPasswordService } from "@/lib/accountPasswordService";
import { passkeyErrorMessage } from "@/lib/passkeyErrorMessage";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import type { Session } from "@/types";
import { AccountPasswordSetConfirm } from "../account/AccountPasswordSetConfirm";

type Proof = Omit<AccountPasswordSetInput, "currentPassword" | "newPassword" | "newPasswordConfirm">;

/**
 * Over the step that has someone choose their account's password before
 * anything else (AuthenticatedAccountGates): where the account has a passkey
 * already, the server asks for it first (password_set_check.go), in the window
 * the account settings ask in. The password typed waits in the step behind it
 * and goes with the passkey's answer; in the app it is set on the browser's
 * page for the account's logins.
 */
export function FirstPasswordConfirm({ session, password, onBack, onChosen }: {
  session: Session; password: string; onBack(): void; onChosen(): void;
}) {
  const { t } = useTranslation(["authGate"]);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const live = useRef(true);
  useEffect(() => { live.current = true; return () => { live.current = false; }; }, []);

  async function setPassword(proof?: Proof, refusal?: (cause: unknown) => string) {
    setBusy("password:set");
    setError("");
    try {
      await accountPasswordService.choose(session, { newPassword: password, newPasswordConfirm: password, ...proof });
      return live.current;
    } catch (caught) {
      if (live.current) setError(refusal?.(caught) || (proof?.passkeyTicket ? passkeyErrorMessage(caught, (key) => t(key), "auth.passkey")
        : productErrorMessage(caught, "accountSecurity.password")));
      return false;
    } finally {
      if (live.current) setBusy("");
    }
  }

  // Whether the browser's page set it.
  const refresh = () => api.readAccountState(session).then((state) => live.current && !state.mustChangePassword, () => false);
  return <AccountPasswordSetConfirm session={session} security={{ busy, error, setPassword, refresh, clearError: () => setError("") }} onBack={onBack} onSet={onChosen} />;
}
