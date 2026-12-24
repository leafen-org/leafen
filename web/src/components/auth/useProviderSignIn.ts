import { useRef, useState } from "react";
import { api } from "@/api";
import { authErrorCodes, type AuthMFAChallenge, type AuthProviderChoice, type AuthProviderChoiceWay } from "@/authWire.generated";
import { completeAuthenticationOnce } from "@/lib/authCompletionService";
import { authErrorLine, authWords, type AuthErrorContext, type AuthText } from "@/lib/authErrorPresentation";
import { authProviderService } from "@/lib/authProviderService";
import { packagedAppName, signInThroughApp } from "@/lib/appSignIn";
import { revokeCurrentServerSession } from "@/lib/productSignOut";
import { leaveForSignInProvider } from "@/lib/reauthReturnPath";
import { serverOrigin } from "@/lib/serverOrigin";
import type { Session } from "@/types";
import type { AuthGateStep } from "./AuthGateScreen";
import { authFailureCode, isMFAChallenge, signInThroughBrowserRound } from "./authGateRounds";

/**
 * A sign-in come back: a provider's, an organization's SSO's (saml), or the
 * app's own through a browser signed in here (app) — its code, and the app's
 * verifier.
 */
export type ProviderReturn = { saml: boolean; app?: boolean; code: string; verifier?: string };

/** What a provider's or SSO's code gave: a session, a 2-step code to ask for, or the choice below. */
export type ProviderResult = Session | AuthMFAChallenge | AuthProviderChoice;

export function isProviderChoice(result: ProviderResult): result is AuthProviderChoice {
  return "choiceRequired" in result;
}

/** The choice on screen, with the sign-in it settles and what the last try said. */
export type ProviderChoiceOffer = { choice: AuthProviderChoice; from: ProviderReturn; error: AuthText };

function exchange(from: ProviderReturn, way?: AuthProviderChoiceWay, session?: Session, replaceOldestSession = false): Promise<ProviderResult | void> {
  if (from.app) return api.exchangeAppSignIn(from.code, from.verifier ?? "", replaceOldestSession);
  return from.saml ? api.exchangeSAMLCompletion(from.code, from.verifier, way, session, replaceOldestSession)
    : api.exchangeAuthProvider(from.code, from.verifier, way, session, replaceOldestSession);
}

/** The work a failed sign-in come back names: the app's own way in is a code's, as "log in with a code" is. */
const failedAs = (from: ProviderReturn): AuthErrorContext => (from.app ? "auth.deviceCode" : "auth.providerExchange");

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
 * account at once. A way the server can't give isn't shown. A sign-in at the
 * account's sign-in limit leaves its code unused (auth_session_room.go): the
 * screen offers to end the least recently used sign-in, as for a password
 * (held), and that choice sends the same code again (replaceOldest) — an
 * account that signs in only through its company's SSO has no other way in.
 */
export function useProviderSignIn(options: {
  /** The packaged app's page, on its own server as on another: no page of the server's for a sign-in to come back to. */
  inApp: boolean;
  retire(): void;
  run<T>(load: () => Promise<T>, publish: (value: T) => void | Promise<void>, context: AuthErrorContext,
    onFailure?: (caught: unknown) => boolean): Promise<void>;
  acceptSession(session: Session): Promise<void>;
  askSecondStep(challenge: AuthMFAChallenge): Promise<void>;
  /** The sign-in screen's offer to end the oldest sign-in, for a refusal at the limit (AuthGate). */
  offerCapacity(caught: unknown): boolean;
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
  // The sign-in the screen's offer at the sign-in limit sends again, while that offer is its.
  const atCapacity = useRef<ProviderReturn | null>(null);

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
        fail: (caught) => { if (!held(caught, from)) options.setError(authErrorLine(caught, "auth.providerExchange")); },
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

  /**
   * The app signs in through the system's browser signed in to this server
   * (app_sign_in.go): one press of "register" there.
   */
  function startInBrowser() {
    options.retire();
    options.setError("");
    options.setNotice(authWords("authGate:appSignIn.browserHint"));
    let from: ProviderReturn = { saml: false, app: true, code: "" };
    void signInThroughBrowserRound({
      open: () => signInThroughApp(`${serverOrigin()}/auth/app?app_name=${encodeURIComponent(packagedAppName())}`, "appSignIn"),
      exchange: (code, verifier) => {
        from = { ...from, code, verifier };
        return completeAuthenticationOnce(`app:${code}`, () => api.exchangeAppSignIn(code, verifier));
      },
      finish: options.acceptSession, setBusy: options.setBusy, setNotice: options.setNotice,
      fail: (caught) => { if (!held(caught, from)) options.setError(authErrorLine(caught, failedAs(from))); },
    });
  }

  /** A refusal at the account's sign-in limit, offered with the sign-in it would send again; false for another. */
  function held(caught: unknown, from: ProviderReturn) {
    if (!options.offerCapacity(caught)) return false;
    atCapacity.current = from;
    return true;
  }

  /** The offer another way made in its place. */
  function forgetCapacity() {
    atCapacity.current = null;
  }

  /** The offer's "end the oldest and continue", when the offer is one of these ways' (true): its code sent again saying so. */
  async function replaceOldest() {
    const from = atCapacity.current;
    if (!from) return false;
    atCapacity.current = null;
    await options.run(() => completeAuthenticationOnce(`${from.app ? "app" : from.saml ? "saml" : "oauth"}:${from.code}:replace`,
      () => exchange(from, undefined, undefined, true) as Promise<ProviderResult>), (result) => finish(result, from),
    failedAs(from), (caught) => held(caught, from));
    return true;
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

  return { offered, waiting, finish, start, startInBrowser, chooseNewAccount, chooseAccount, leave, joinChosenAccount, held, forgetCapacity, replaceOldest };
}
