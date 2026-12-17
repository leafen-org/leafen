import { useRef, useState } from "react";
import { api } from "@/api";
import { authErrorCodes, type AuthMFAChallenge, type AuthProviderChoice, type AuthProviderChoiceWay } from "@/authWire.generated";
import { completeAuthenticationOnce } from "@/lib/authCompletionService";
import { authErrorLine, authWords, type AuthErrorContext, type AuthText } from "@/lib/authErrorPresentation";
import { authProviderService } from "@/lib/authProviderService";
import { signInThroughApp } from "@/lib/appSignIn";
import { revokeCurrentServerSession } from "@/lib/productSignOut";
import { leaveForSignInProvider } from "@/lib/reauthReturnPath";
import type { Session } from "@/types";
import type { AuthGateStep } from "./AuthGateScreen";
import { authFailureCode, isMFAChallenge, signInThroughBrowserRound } from "./authGateRounds";

/** A provider's or an organization's SSO's sign-in come back: its code, and the app's verifier. */
export type ProviderReturn = { saml: boolean; code: string; verifier?: string };

/** What a provider's or SSO's code gave: a session, a 2-step code to ask for, or the choice below. */
export type ProviderResult = Session | AuthMFAChallenge | AuthProviderChoice;

export function isProviderChoice(result: ProviderResult): result is AuthProviderChoice {
  return "choiceRequired" in result;
}

/** The choice on screen, with the sign-in it settles and what the last try said. */
export type ProviderChoiceOffer = { choice: AuthProviderChoice; from: ProviderReturn; error: AuthText };

function exchange(from: ProviderReturn, way?: AuthProviderChoiceWay, session?: Session): Promise<ProviderResult | void> {
  return from.saml ? api.exchangeSAMLCompletion(from.code, from.verifier, way, session)
    : api.exchangeAuthProvider(from.code, from.verifier, way, session);
}

/**
 * Signing in through the server's sign-in providers and finishing their and
 * the organization's SSO's sign-ins (AuthGate). When the address the sign-in
 * proved is one another account holds without having proven it, the server
 * hands no account over and its person chooses (auth_provider_choice.go):
 * "그 계정으로 로그인" opens the sign-in ways with the address filled and a
 * line saying so on each of its steps (ProviderChoiceWaiting), and the first
 * sign-in made here — a code, the password and
 * its 2-step code, a passkey — joins the provider to that account before the
 * screen hands the session on (joinChosenAccount): another account's sign-in
 * ends and the choice comes back saying so. "새 계정 만들기" makes the
 * account at once. A way the server can't give isn't shown.
 */
export function useProviderSignIn(options: {
  /** The packaged app's page, on its own server as on another: no page of the server's for a sign-in to come back to. */
  inApp: boolean;
  retire(): void;
  run<T>(load: () => Promise<T>, publish: (value: T) => void | Promise<void>, context: AuthErrorContext): Promise<void>;
  acceptSession(session: Session): Promise<void>;
  askSecondStep(challenge: AuthMFAChallenge): Promise<void>;
  switchStep(step: AuthGateStep): void;
  setBusy(value: boolean): void;
  setEmail(value: string): void;
  setError(value: AuthText): void;
  setNotice(value: AuthText): void;
}) {
  const [offered, setOffered] = useState<ProviderChoiceOffer | null>(null);
  // "그 계정으로 로그인" was chosen: the sign-in it waits for, and its
  // account's address, which the sign-in steps show.
  const chosen = useRef<ProviderChoiceOffer | null>(null);
  const [waiting, setWaiting] = useState("");

  function wait(offer: ProviderChoiceOffer | null) {
    chosen.current = offer;
    setWaiting(offer?.choice.email ?? "");
  }

  async function finish(result: ProviderResult, from: ProviderReturn) {
    if (isProviderChoice(result)) {
      wait(null);
      setOffered({ choice: result, from, error: "" });
      options.setBusy(false);
      return;
    }
    if (!isMFAChallenge(result)) return options.acceptSession(result);
    // A sign-in provider's sign-in asks an account with 2-step verification
    // for its code next, as a password does.
    await options.askSecondStep(result);
    options.setBusy(false);
  }

  function start(provider: string) {
    options.retire();
    options.setError("");
    if (options.inApp) {
      // The app signs in in the system's browser, which brings the sign-in
      // back to the app; the screen stays usable meanwhile.
      options.setNotice(authWords("authGate:finishInBrowser"));
      let from: ProviderReturn = { saml: false, code: "" };
      void signInThroughBrowserRound({
        open: () => signInThroughApp(authProviderService.startURL(provider)),
        exchange: (code, verifier) => {
          from = { saml: false, code, verifier };
          return completeAuthenticationOnce(`oauth:${code}`, () => authProviderService.exchange(code, verifier));
        },
        finish: (result) => finish(result, from), setBusy: options.setBusy, setNotice: options.setNotice,
        fail: (caught) => options.setError(authErrorLine(caught, "auth.providerExchange")),
      });
      return;
    }
    options.setBusy(true);
    try {
      leaveForSignInProvider(authProviderService.startURL(provider), () => options.setBusy(false));
    } catch (caught) {
      options.setError(authErrorLine(caught, "auth.providerExchange"));
      options.setBusy(false);
    }
  }

  function chooseNewAccount() {
    if (!offered) return;
    const { from } = offered;
    void options.run(() => exchange(from, "new") as Promise<ProviderResult>, async (result) => {
      setOffered(null);
      await finish(result, from);
    }, "auth.providerExchange");
  }

  function chooseAccount() {
    if (!offered) return;
    wait(offered);
    setOffered(null);
    options.switchStep("signin");
    options.setEmail(offered.choice.email);
  }

  function leave() {
    wait(null);
    setOffered(null);
    options.switchStep("signin");
  }

  /**
   * Before a session made here is handed on: the account "그 계정으로 로그인"
   * asked for takes the provider's proof. Another account's sign-in ends and
   * the choice comes back (false); a choice that ran out leaves the session
   * as it is, the provider offering the choice again next time.
   */
  async function joinChosenAccount(session: Session): Promise<boolean> {
    const asked = chosen.current;
    if (!asked) return true;
    // Its line stays while the screen hands the session on.
    chosen.current = null;
    try {
      await exchange(asked.from, "account", session);
      return true;
    } catch (caught) {
      if (authFailureCode(caught) !== authErrorCodes.providerChoiceOtherAccount) return true;
      await revokeCurrentServerSession(api, session).catch(() => undefined);
      options.setBusy(false);
      wait(null);
      setOffered({ ...asked, error: authWords("authGate:providerChoice.otherAccount", { email: asked.choice.email }) });
      return false;
    }
  }

  return { offered, waiting, finish, start, chooseNewAccount, chooseAccount, leave, joinChosenAccount };
}
