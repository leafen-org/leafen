import type { Dispatch, SetStateAction } from "react";
import { api } from "@/api";
import { authErrorCodes, type PasskeyCapability } from "@/authWire.generated";
import { completeAuthenticationOnce } from "@/lib/authCompletionService";
import { authErrorLine, authLine, authWords, productErrorLine, type AuthErrorContext, type AuthText } from "@/lib/authErrorPresentation";
import { authProviderService, type AuthProviderOption } from "@/lib/authProviderService";
import { instanceBootstrapService } from "@/lib/instanceBootstrapService";
import { administratorCodeAnswered, askAdministratorCode } from "@/lib/administratorCodeAsk";
import { appServerEntry } from "@/lib/appServerEntry";
import { answerWaitMs } from "@/lib/serverAnswers";
import { isServerUnreachable } from "@/lib/serverReach";
import { settleEarlierOwner } from "@/lib/packagedClient";
import { isPackagedClient } from "@/lib/packagedOrigins";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import { leaveForSignInProvider } from "@/lib/reauthReturnPath";
import { signupClosedNotice } from "@/lib/signupInvitation";
import { tabSuggestedName } from "@/lib/suggestedNames";
import { i18next, returnToDeviceLanguage } from "@/i18n";
import type { Session } from "@/types";
import type { AuthGateStep } from "./AuthGateScreen";
import { type CompanySignInOffer, companySignInOffer, companySignInThroughApp } from "./CompanySignIn";
import { spendAuthEntry, unusedAuthEntry } from "./initialAuthEntry";
import { noteSignedInByLink } from "../../../../shared-web/src/signedInByLink";
import { invitationDetailsOf } from "./invitationLead";
import { deadResetLink, isSessionCapacity } from "./authGateRounds";
import type { SignupInvitationState } from "./useSignupInvitation";
import { isProviderChoice, type ProviderResult, type ProviderReturn } from "./useProviderSignIn";

/**
 * Before a step: "checking" while the start reads the server, and
 * "server-away" once the server can't be reached, is updating, or hasn't
 * answered in a few seconds (SignInWaiting.tsx, which says which and goes on
 * once it answers).
 */
export type AuthGateControllerStep = AuthGateStep | "checking" | "server-away";

// How long the start waits for the server before saying it hasn't reached
// it, or a few of its round trips where longer (answerWaitMs). A start on a
// NAS-class server answers in about a second.
const SERVER_WAIT_MS = 5_000;
// How long the ways in wait, past the rest the start reads, for whether the server shows its administrator a code,
// and an invitation's name step for whether the invitation still lets anyone in.
const CODE_WAIT_MS = 1_000;

type Set<T> = Dispatch<SetStateAction<T>>;

/** What the sign-in page's start reads and sets of the page (AuthGate). */
export type AuthGateStart = {
  onReturn?: () => void;
  /** Nobody is signed in here: not a link opened over a sign-in, nor an account being added beside one. */
  signedOut: boolean;
  /** The ways in say how the server's away administrator gets a one-time code (SignInWays): whether it has one is asked with the rest. */
  saysAdministratorCode: boolean;
  /** The address's invitation (useSignupInvitation.ts). */
  invitation: SignupInvitationState;
  /** A step opened at the sign-in limit keeps its offer past the step's reset. */
  capacityOfferOpened: { current: boolean };
  /** Set to the start's next try, which the "server-away" screen asks for; it ends with that try. */
  startAgain: { current: () => Promise<void> };
  acceptSession(session: Session): Promise<void>;
  /** A provider's or the organization's SSO's sign-in come back (useProviderSignIn.ts). */
  finishProviderAuthentication(result: ProviderResult, from: ProviderReturn): Promise<void>;
  /** Its refusal at the account's sign-in limit, offered the choice to end the oldest sign-in with that sign-in kept (useProviderSignIn.ts). */
  providerAtCapacity(caught: unknown, from: ProviderReturn): boolean;
  setStep: Set<AuthGateControllerStep>;
  setBusy: Set<boolean>;
  setError: Set<AuthText>;
  setNotice: Set<AuthText>;
  setDeviceCode: Set<string>;
  setPassword: Set<string>;
  setPasswordConfirm: Set<string>;
  setResetLinkDead: Set<boolean>;
  setProviders: Set<AuthProviderOption[]>;
  setPasskeyCapability: Set<PasskeyCapability | null>;
  setEmailRecoveryAvailable: Set<boolean>;
  setCompanySignIn: Set<CompanySignInOffer>;
  setSignupPolicy: Set<{ closed: boolean; contact: string; mail: boolean }>;
  /** The name the setup or invitation step suggests, sent when the person types none (AuthGateScreen.tsx). */
  setSuggestedName: Set<string>;
  setEmail: Set<string>;
  setSessionCapacityOffered: Set<boolean>;
  setSetupCode: Set<string>;
  setSetupCodeNeeded: Set<boolean>;
};

/**
 * The sign-in page's start, once as it opens: an earlier version's owner on
 * the app's own window, a provider's or SAML's return, a link from mail (an
 * email check, a password reset), a device code's link, and otherwise the
 * server's state and runtime settings, which open setup, an invitation or
 * sign-in. A server that doesn't answer, or says it is away or updating,
 * opens "server-away" instead of a step, and what the address asked for is
 * tried again with the start's next try — the newest try alone sets the
 * page (2026-11-23: an app pointed at a server that was off showed the
 * sign-in ways with no word, and pressing them did nothing). It answers the
 * page's cleanup.
 */
export function startAuthGate(gate: AuthGateStart): () => void {
  const {
    onReturn, signedOut, saysAdministratorCode, invitation, capacityOfferOpened, startAgain, acceptSession, finishProviderAuthentication,
    providerAtCapacity, setStep, setBusy, setError, setNotice, setDeviceCode, setPassword, setPasswordConfirm, setResetLinkDead, setProviders,
    setPasskeyCapability, setEmailRecoveryAvailable, setCompanySignIn, setSignupPolicy, setSuggestedName, setEmail,
    setSessionCapacityOffered, setSetupCode, setSetupCodeNeeded,
  } = gate;
  const signupInvitation = invitation.token;
  let mounted = true;
  let tries = 0;
  const start = async (again = false) => {
    const attempt = ++tries;
    // A try the page left, or a newer one took over from, sets nothing.
    const live = () => mounted && attempt === tries;
    const late = setTimeout(() => {
      if (live()) setStep((current) => (current === "checking" ? "server-away" : current));
    }, answerWaitMs(SERVER_WAIT_MS));
    const entry = unusedAuthEntry();
    let errorContext: AuthErrorContext = "auth.bootstrap";
    // What the app's shell handed for its own server (appServerEntry).
    const appServer = appServerEntry();
    // A link or a sign-in come back that is refused opens the ways in with
    // why, as every other start does — the server's sign-in providers and the
    // company's sign-in among them, to start again by. One the server gave no
    // answer to waits for the next try.
    const refused = (context: AuthErrorContext) => (caught: unknown) => {
      if (!live() || isServerUnreachable(caught)) throw caught;
      setError(authErrorLine(caught, context));
      return null;
    };
    // A provider's or SSO's return at the account's sign-in limit opens the
    // sign-in ways with the choice to end the oldest sign-in, its code kept
    // for it; anything else it failed with is said.
    let providerAtLimit = false;
    const returnRefused = (from: ProviderReturn) => (caught: unknown) => {
      if (!live() || !providerAtCapacity(caught, from)) return refused("auth.providerExchange")(caught);
      providerAtLimit = true;
      return null;
    };
    try {
      // With nobody signed in here, the page reads in this device's language
      // (returnToDeviceLanguage) before it draws a step or signs anyone in,
      // however the last sign-in ended: asked for, in this tab or another, or
      // no longer taken by the server — an earlier server's at this address,
      // one ended elsewhere. The next account's first steps before it has a
      // language read in it too, not in the ended account's (2026-12-07: a
      // Korean browser holding an English account's ended sign-in drew the
      // sign-in, "choose your password" and 2-step screens in English). The
      // page switches in place: with no sign-in yet, nothing held in it
      // (a password handed to the next step) is lost to a reload.
      if (signedOut) {
        await returnToDeviceLanguage().catch(() => undefined);
        if (!live()) return;
      }
      if (appServer.capability && !onReturn) {
        // An earlier version's hidden owner signs in on its app's window
        // once more; the app keeps the sign-in and the capability ends.
        const earlierOwner = appServer.capability;
        try {
          const session = await completeAuthenticationOnce(
            `local-owner:${earlierOwner}`,
            () => api.exchangeLocalOwnerCapability(earlierOwner),
          );
          if (live()) {
            await acceptSession(session);
            void settleEarlierOwner(session);
          }
          return;
        } catch {
          // Settled meanwhile: the account signs in as any other.
        }
      }
      if (entry.pathname === "/auth/callback" && entry.failure) {
        // Shown on the sign-in page, which the rest of the start opens; a
        // closed sign-up says so once the server's contact is read.
        if (entry.failure.code !== authErrorCodes.signupRestricted) {
          setError(productErrorLine(Object.assign(new Error(entry.failure.code), entry.failure),
            "auth.providerExchange", { receipt: true }));
        }
      } else if (entry.pathname === "/auth/callback") {
        errorContext = "auth.providerExchange";
        if (!entry.credential) {
          setError(authWords("authGate:linkMissingToken"));
          setStep("auth-action-result");
          setBusy(false);
          return;
        }
        const code = entry.credential;
        const result = await completeAuthenticationOnce(
          `oauth:${code}`,
          () => authProviderService.exchange(code),
        ).catch(returnRefused({ saml: false, code }));
        if (result && live()) await finishProviderAuthentication(result, { saml: false, code });
        // A choice to make first shows over the sign-in ways, which load below for its "log in to that account".
        if (result && !isProviderChoice(result)) return;
      }
      if (entry.pathname === "/verify-email") {
        errorContext = "auth.emailVerification";
        if (!entry.credential) {
          setError(authWords("authGate:actionMissingToken"));
          setStep("auth-action-result");
          setBusy(false);
          return;
        }
        const session = await completeAuthenticationOnce(
          `email:${entry.credential}`,
          () => api.confirmEmailVerification(entry.credential),
        ).catch(refused("auth.emailVerification"));
        if (session) {
          if (live()) await acceptSession(session);
          return;
        }
      }
      // A code that can't join leaves its own step open with why, once the page is ready.
      let deviceFailure: AuthText = "";
      // At the account's sign-in limit the step offers to end the oldest one.
      let deviceAtCapacity = false;
      // A QR's code signs in at once, a phone's browser too, as the window
      // that shows the QR says; the app is offered on the page it opens,
      // signing in there through this browser (OpenInAppBand) — 2026-12-02:
      // a phone met the code's step to press "계속" on after "찍으면 바로
      // 로그인됩니다".
      if (entry.pathname === "/device") {
        const code = entry.credential;
        setDeviceCode(code);
        try {
          const session = await completeAuthenticationOnce(`device:${code}`, () => api.joinWithDeviceCode(code));
          // Whose account the link opened is said once past the sign-in, as whoever opened it may not be its person.
          if (live()) { noteSignedInByLink(session); await acceptSession(session); }
          return;
        } catch (caught) {
          deviceAtCapacity = isSessionCapacity(caught);
          deviceFailure = deviceAtCapacity ? "" : authErrorLine(caught, "auth.deviceCode");
        }
      }
      if (entry.pathname === "/auth/saml/callback") {
        errorContext = "auth.providerExchange";
        if (!entry.credential) {
          setError(authWords("authGate:actionMissingToken"));
          setStep("auth-action-result");
          setBusy(false);
          return;
        }
        const result = await completeAuthenticationOnce(
          `saml:${entry.credential}`,
          () => api.exchangeSAMLCompletion(entry.credential) as Promise<ProviderResult>,
        ).catch(returnRefused({ saml: true, code: entry.credential }));
        if (result && live()) await finishProviderAuthentication(result, { saml: true, code: entry.credential });
        if (result && !isProviderChoice(result)) return;
      }
      if (entry.pathname === "/auth/saml" && !entry.organization) {
        // An address naming no organization has no sign-in to go to: the
        // sign-in page the rest of the start opens says so, in its own words
        // held as what to say (lib/authLine.ts), as a refused provider
        // return does above.
        setError(authWords("authGate:providerNotReady"));
      } else if (entry.pathname === "/auth/saml" && isPackagedClient()) {
        // The app's window has no page of the server's to come back to: the
        // sign-in comes back to the app through the system's browser while
        // the sign-in ways load below (CompanySignIn.tsx).
        void companySignInThroughApp({ connectionId: entry.organization }, {
          setBusy, setNotice, finish: finishProviderAuthentication,
          fail: (caught, from) => { if (!providerAtCapacity(caught, from)) setError(authErrorLine(caught, "auth.providerExchange")); },
        });
      } else if (entry.pathname === "/auth/saml") {
        errorContext = "auth.providerExchange";
        // Sign-in comes back to the address it started at, which takes the
        // way back as a path (2026-10-20: a whole address was refused).
        leaveForSignInProvider(api.authSAMLStartURL(entry.organization, "/auth/saml/callback"), () => setBusy(false));
        return;
      }
      if (entry.pathname === "/reset-password") {
        if (!live()) return;
        setPassword("");
        setPasswordConfirm("");
        setStep(entry.credential ? "password-reset" : "auth-action-result");
        setError(entry.credential ? "" : authWords("authGate:actionMissingToken"));
        setBusy(false);
        // The link is checked as the page opens, not after both fields are typed.
        if (entry.credential) {
          api.checkPasswordReset(entry.credential).catch((caught: unknown) => {
            if (!live() || !deadResetLink(caught)) return;
            setResetLinkDead(true);
            setError(authErrorLine(caught, "auth.passwordResetConfirm"));
          });
        }
        return;
      }

      // Asked beside the rest where this start opens the ways in, an address of nothing else and no invitation (a server
      // not set up yet has no administrator to show one), so the line it brings is drawn with them.
      const codeAsked = saysAdministratorCode && !signupInvitation && !deviceFailure && !deviceAtCapacity ? askAdministratorCode() : null;
      const [status, providerOptions, runtime, passkeyOptions] = await Promise.all([
        instanceBootstrapService.readStatus(),
        authProviderService.listOptions().catch(() => []),
        // A later try reads them anew: one the server never answered may still be waiting.
        fetchRuntimeConfig(again),
        api.passkeyCapability(),
      ]);
      // The address's link has had its one go here — a refused device code
      // or provider return says why below, a setup code fills its field —
      // so a sign-out later in this load doesn't try it again.
      spendAuthEntry();
      if (!live()) return;
      setProviders(providerOptions);
      setPasskeyCapability(passkeyOptions);
      setEmailRecoveryAvailable(runtime.config.emailRecoveryAvailable);
      setCompanySignIn(companySignInOffer(runtime.config));
      setSignupPolicy({ closed: runtime.config.signupClosed, contact: runtime.config.signupContact, mail: runtime.config.emailRecoveryAvailable });
      if (entry.failure?.code === authErrorCodes.signupRestricted) {
        setError(authLine((t) => signupClosedNotice(t, runtime.config.signupContact, runtime.config.emailRecoveryAvailable)));
      }
      // An invitation in the address opens sign-up, with the invited
      // address where it is an email invitation.
      if (!status?.setupAvailable && signupInvitation) {
        // An invitation asks only a name.
        setSuggestedName((current) => current || tabSuggestedName(i18next.language));
        // Read before the name is asked, so one that lets no one in says so in its place.
        let ended = false;
        const read = api.signupInvitation(signupInvitation).then((found) => {
          if (!live()) return;
          // An invitation by name starts with the name its inviter wrote.
          if (found.name) setSuggestedName(found.name);
          invitation.setDetails(invitationDetailsOf(found));
          if (!found.email) return;
          invitation.setEmail(found.email);
          setEmail(found.email);
        }, (caught: unknown) => {
          // One used, withdrawn or old makes no account and leaves (useSignupInvitation.ts): its
          // person may have one. Another failure says what it was, the invitation kept to try again.
          ended = true;
          if (!live() || invitation.end(caught)) return;
          setStep("signin");
          setError(authErrorLine(caught, "auth.signUp"));
        });
        await Promise.race([read, new Promise((done) => setTimeout(done, CODE_WAIT_MS))]);
        if (!live()) return;
        if (!ended) setStep("invitation");
      } else if ((deviceFailure || deviceAtCapacity) && !status?.setupAvailable) {
        setStep("device-code");
        setError(deviceFailure);
        capacityOfferOpened.current = deviceAtCapacity;
        setSessionCapacityOffered(deviceAtCapacity);
      } else if (status?.setupAvailable) {
        // Nobody has signed in on a server not set up: an account this
        // browser remembers is another server's and doesn't set the language,
        // a link opened over its sign-in too (signedOut does the rest).
        await returnToDeviceLanguage().catch(() => undefined);
        if (!live()) return;
        // A friendly name to start with, which the person changes at will;
        // the code comes from the setup link or is typed.
        // In the app's window, the person's name on the device and the
        // code its shell handed.
        setSuggestedName((current) => current || appServer.name || tabSuggestedName(i18next.language));
        const linked = entry.pathname === "/setup" ? entry.credential : appServer.setupCode ?? "";
        setSetupCode(linked);
        setSetupCodeNeeded(status.setupAuthorizationRequired && !linked);
        setStep("setup");
      } else {
        if (codeAsked && administratorCodeAnswered() === null) {
          await Promise.race([codeAsked, new Promise((done) => setTimeout(done, CODE_WAIT_MS))]);
          if (!live()) return;
        }
        // The offer stays past the step's reset, as a device code link's does.
        if (providerAtLimit) capacityOfferOpened.current = true;
        setStep("signin");
      }
      setBusy(false);
    } catch (caught) {
      if (!live()) return;
      // No answer, or the server says it is away or updating: the link the
      // address carries waits for the next try, and the screen says so
      // (SignInWaiting.tsx) — not a line to reload under ways that can't work.
      if (isServerUnreachable(caught)) {
        setStep("server-away");
        setBusy(false);
        return;
      }
      // A link that failed (an email check, a provider's return) isn't tried again either.
      spendAuthEntry();
      setError(authErrorLine(caught, errorContext));
      setStep("signin");
      setBusy(false);
    } finally {
      clearTimeout(late);
    }
  };
  startAgain.current = () => start(true);
  void start();
  return () => { mounted = false; };
}
