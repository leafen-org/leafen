import { useEffect, useRef } from "react";
import { api } from "@/api";
import type { SignupInvitationState } from "./useSignupInvitation";

/**
 * An invitation's name step left open is read again as its person comes back
 * to it — its tab shown again, or its link opened again in it, which loads
 * nothing —, so one turned off or taken back meanwhile says so there, not
 * once a name is typed and sent. Any other failure leaves the step as it is:
 * sending the name says it.
 */
export function useInvitationReadAgain(invitation: SignupInvitationState, asked: boolean) {
  const { token } = invitation;
  const end = useRef(invitation.end);
  end.current = invitation.end;
  useEffect(() => {
    if (!asked || !token) return undefined;
    let shown = true;
    const read = () => {
      if (document.visibilityState !== "visible") return;
      api.signupInvitation(token).catch((caught: unknown) => { if (shown) end.current(caught); });
    };
    document.addEventListener("visibilitychange", read);
    window.addEventListener("popstate", read);
    return () => {
      shown = false;
      document.removeEventListener("visibilitychange", read);
      window.removeEventListener("popstate", read);
    };
  }, [asked, token]);
}
