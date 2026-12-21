import { useState } from "react";
import { api } from "@/api";
import { authErrorCodes } from "@/authWire.generated";
import { completeAuthenticationOnce } from "@/lib/authCompletionService";
import { authWords, type AuthErrorContext, type AuthText } from "@/lib/authErrorPresentation";
import { markFreshAccount } from "@/lib/freshAccount";
import { invitedAddressSaid } from "@/lib/signupInvitation";
import type { Session } from "@/types";
import { authFailureCode } from "./authGateRounds";
import type { SignupInvitationState } from "./useSignupInvitation";

/**
 * An invitation taken by a name (auth_invitation_join.go): the account is
 * made and its person is in. One whose address has an account here already
 * goes to the email sign-in, which says to log in to it; where that account
 * never proved the address, it may be someone else's, and `asNew` there makes
 * a new one all the same, under the name typed before.
 */
export function useInvitationJoin({ invitation, name, run, accept, toCompany, toEmailSignIn, setNotice, setError }: {
  invitation: SignupInvitationState;
  name: string;
  run: (load: () => Promise<Session>, publish: (session: Session) => Promise<void>, context: AuthErrorContext, onFailure: (caught: unknown) => boolean) => Promise<void>;
  accept: (session: Session, madeByInvitation: boolean) => Promise<void>;
  /** Goes on to the company's sign-in where the address needs it. */
  toCompany: (caught: unknown) => boolean;
  toEmailSignIn: () => void;
  setNotice: (notice: AuthText) => void;
  setError: (error: AuthText) => void;
}) {
  // The invitation whose address an account here only says is its own.
  const [held, setHeld] = useState("");
  const token = invitation.token;
  async function join(withoutEmail = false) {
    if (!name) {
      setError(authWords("authGate:enterName"));
      return;
    }
    await run(
      () => completeAuthenticationOnce(`invitation:${token}:${name}${withoutEmail ? ":new" : ""}`, () => api.joinWithInvitation(token, name, withoutEmail)),
      async (session) => {
        invitation.leaveAddress();
        markFreshAccount(session.user.id);
        await accept(session, true);
      },
      "auth.signUp",
      (caught) => {
        if (toCompany(caught)) return true;
        if (authFailureCode(caught) !== authErrorCodes.accountExists) return false;
        // The invitation's address has an account: it signs in to accept it.
        const said = invitedAddressSaid(caught);
        toEmailSignIn();
        setHeld(said ? token : "");
        setNotice(authWords(said ? "authGate:invitationAddressUsed" : "authGate:invitationSignIn"));
        return true;
      },
    );
  }
  return { join, joinAsNew: held && held === token ? () => void join(true) : undefined };
}
