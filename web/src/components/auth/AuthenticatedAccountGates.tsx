import { type FormEvent, type ReactNode, startTransition, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useAttemptNotice } from "@/lib/useNoticeFor";
import { takeFreshAccount } from "@/lib/freshAccount";
import { firstRunLanguage, forgetFirstRunLanguage, languageChosenAhead } from "@/lib/firstRunLanguage";
import { firstRunSetupState, hearFirstRun, readFirstRunStepsAhead, type FirstRunState } from "@/lib/firstRunSteps";
import { followAcrossTabs, hearTabs, tellTabs } from "@/lib/followAcrossTabs";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { authBounds, authErrorCodes, type AccountLanguagePreference, type AccountLanguageState } from "@/authWire.generated";
import {
  applyAccountLanguage,
  hasCachedLanguagePreference,
  isSelectableLanguagePreference,
  resolvedLanguageForPreference,
  signedOutLanguage,
} from "@/i18n";
import { createAccountLanguageService } from "@/lib/accountLanguageService";
import { useAccountLanguageFollow } from "@/lib/accountLanguageFollow";
import { agentSignedInJustNow } from "@/lib/agentCodeSignIn";
import { settleAccountLanguage } from "@/lib/accountLanguageSettled";
import { useAccountDisplayPreferenceSync } from "@/lib/displayPreferences";
import { errorField } from "@/lib/errorField";
import { heldParens } from "@/lib/heldParens";
import { accountPasswordService } from "@/lib/accountPasswordService";
import { clearSessionIfCurrent, loadSession } from "@/lib/authSessionStore";
import { onSignInHeldResponse } from "@/lib/signedOutResponse";
import { useProductToast } from "@/lib/productToast";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import { revokeCurrentServerSession } from "@/lib/productSignOut";
import { forgetSignInPassword, readSignInPassword } from "@/lib/signInPasswordHandoff";
import {
  readAuthenticatedAccountGateState,
  type AuthenticatedAccountGateState,
} from "@/lib/authenticatedAccountGateState";
import { productErrorLine, type AuthLine } from "@/lib/authErrorPresentation";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import { resetDocumentChrome } from "@/lib/documentChrome";
import { prepareInitialWorkspace } from "@/lib/initialWorkspaceSetup";
import { newId } from "@/lib/ids";
import { changeGoesElsewhere } from "@/lib/changesElsewhere";
import { openSettled, type SettledLanguage } from "@/lib/firstAdministratorStart";
import { ProductLoadingScreen } from "@/components/loading/ProductLoadingScreen";
import type { Session } from "@/types";
import styles from "../AuthGate.module.css";
import { FirstPasswordConfirm } from "./FirstPasswordConfirm";
import { LanguageStep, LeafenBrand } from "./LanguageStep";
import { TwoStepEnrolmentStep } from "./TwoStepEnrolmentStep";
import { stepSignOutAgreed } from "./stepSignOutAsked";
import { tellStepTaken, useStepTakenElsewhere } from "./stepTakenElsewhere";
import { passwordAcceptable } from "@/lib/passwordRule";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { serverBandOf, serverStandingOf } from "../../../../shared-web/src/serverStanding";

type Gate = "checking" | "clear" | "password" | "twoStep" | "language";

const accountGateTransport = {
  readPasswordState: (session: Session, signal?: AbortSignal) => api.readAccountState(session, signal),
  readLanguageState: (session: Session, signal?: AbortSignal) => api.readAccountLanguage(session, signal),
  takesNoChanges: () => fetchRuntimeConfig({ within: STANDING_READ_WITHIN_MS })
    .then(({ config }) => serverBandOf(serverStandingOf(config)) !== null),
};
// Where the server's data is, as the app's start read it a moment ago.
const STANDING_READ_WITHIN_MS = 15_000;

// Where the language step went once done (lib/firstAdministratorStart.ts).
type Settled = SettledLanguage;
// What a tab tells the person's other tabs of the step (followAcrossTabs):
// the language as it read it, or, once it finished the step, with where it
// went, which they follow without asking anything.
type LanguageWord = AccountLanguageState & { settled?: Settled };
const languageTopic = (userId: string) => `account-language:${userId}`;

export function AuthenticatedAccountGates({
  children,
  session,
  onSession,
  onStepsOver,
}: {
  children?: ReactNode;
  session: Session;
  onSession(session: Session | null): void;
  /**
   * The sign-in goes on to something other than the documents
   * (useFirstSteps.tsx): only what it owes the server is asked — its password
   * and 2-step verification, not the account's language, which is the
   * documents' own step — and this is told once none of it is left.
   */
  onStepsOver?(): void;
}) {
  const { t } = useTranslation([
    "authGate",
    "workspaceSettingsDialog",
    "importDialog",
    "settingsErrors",
  ]);
  // The account's display preferences, as this device last saw them and
  // then as the server keeps them.
  useAccountDisplayPreferenceSync(session);
  // Its language, changed elsewhere while it is open, moves the page to it.
  useAccountLanguageFollow(session);
  // The first run's steps are known before the workspace opens on them.
  useEffect(() => { readFirstRunStepsAhead(session); }, [session]);
  const stepsAlone = onStepsOver !== undefined;
  const cachedLanguage = stepsAlone || hasCachedLanguagePreference(session.user.id);
  // An account made here just now asks its language at once, unless it came
  // with the one chosen on the first screen, which it takes without asking
  // (lib/freshAccount.ts); null when it wasn't made here.
  const [fresh] = useState(() => (cachedLanguage ? null : takeFreshAccount(session.user.id)));
  const freshAccount = fresh !== null;
  // One whose language was chosen ahead takes the one its step would offer
  // without the step, when the step's turn comes — signed in, made by an
  // invitation's name or by an administrator — as a first setup does
  // (lib/firstRunLanguage.ts languageChosenAhead): one an agent signed the
  // app in to a moment ago (lib/agentCodeSignIn.ts), one whose person chose
  // the language in this browser before any account here (the first
  // screen's language step, the sign-in screen's foot), and one being added
  // from the person's account here, which carried its language to it. A
  // language this browser only took from the device is asked, and so is one
  // the account couldn't keep (no longer offered).
  const [chosenAhead] = useState(() => !cachedLanguage && (agentSignedInJustNow(session.user.id)
    || isSelectableLanguagePreference(languageChosenAhead())));
  const [gate, setGate] = useState<Gate>(stepsAlone ? "checking" : cachedLanguage ? "clear" : fresh === "" && !chosenAhead ? "language" : "checking");
  const [languageRequired, setLanguageRequired] = useState(!cachedLanguage);
  // Its organization asks for a password and 2-step verification, which it
  // hasn't turned on yet — or, on, this sign-in hasn't shown its code (twoStepConfirm).
  const [twoStepRequired, setTwoStepRequired] = useState(false);
  const [twoStepConfirm, setTwoStepConfirm] = useState(false);
  // Asked again when the server holds this sign-in to its first steps while
  // the app is open: its organization turned that rule on meanwhile.
  const [heldAgain, setHeldAgain] = useState(0);
  // What the held answers refused meanwhile isn't said over the steps: the
  // steps say why, and the work waits for them.
  const { dismissErrors } = useProductToast();
  useEffect(() => onSignInHeldResponse((token) => {
    if (token === session.token) setHeldAgain((count) => count + 1);
  }), [session]);
  // The temporary password typed at sign-in a moment ago, not asked again.
  const [currentPassword, setCurrentPassword] = useState(() => readSignInPassword(session.user.id));
  const [currentPasswordHanded, setCurrentPasswordHanded] = useState(() => currentPassword !== "");
  // Nobody knows the password yet: the person chooses one, typing none first.
  const [choosing, setChoosing] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [nextPassword, setNextPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  // The device's language, or the one chosen on the first screen before signing in here.
  const recommendedLanguage = useMemo(signedOutLanguage, []);
  const [selectedLanguage, setSelectedLanguage] = useState<AccountLanguagePreference>(
    () => (firstRunLanguage() || recommendedLanguage) as AccountLanguagePreference,
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useAttemptNotice<string>(currentPassword, nextPassword, confirmPassword);
  // The language step's red line, held as what to say: the step says it in
  // the language chosen on it, which the page may not read in yet.
  const [languageError, setLanguageError] = useAttemptNotice<AuthLine>(selectedLanguage);
  // The field a refused change is about, marked invalid and read with the red line.
  const [rejectedField, setRejectedField] = useState<"current" | "next" | "confirm">("next");
  const rejection = (field: typeof rejectedField, help?: string) => error && rejectedField === field
    ? { "aria-invalid": true as const, "aria-describedby": [help, "must-change-error"].filter(Boolean).join(" ") }
    : { "aria-describedby": help };
  const operationGeneration = useRef(0);
  const initialWorkspaceRequest = useRef(newId());
  const languageSubmission = useRef<AbortController | null>(null);
  const cleared = useRef(false);

  // The last step over, for one that goes on elsewhere.
  const stepsOver = useRef(onStepsOver);
  stepsOver.current = onStepsOver;
  useEffect(() => { if (gate === "clear") stepsOver.current?.(); }, [gate]);

  // A step taken meanwhile on another screen signed in to the account — a
  // page's tab of the app, where the account was added — is read anew here
  // as this screen is seen again (stepTakenElsewhere.ts); one the server can't
  // be asked about now stays as it is.
  const takenElsewhere = useStepTakenElsewhere(busy || gate === "checking" || gate === "clear" ? null : gate, accountGateTransport, session);
  // Read anew for that, the step shown stays till the next is known: no blank screen comes between.
  const takenBefore = useRef(takenElsewhere);

  // Checked still, the screen is loading and names nothing yet.
  useLayoutEffect(() => {
    if (gate !== "clear") resetDocumentChrome(gate === "checking");
  }, [gate]);

  useEffect(() => {
    const controller = new AbortController();
    const generation = ++operationGeneration.current;
    const quietly = takenBefore.current !== takenElsewhere;
    takenBefore.current = takenElsewhere;
    if (!cachedLanguage && !freshAccount && !quietly) setGate("checking");
    void readAuthenticatedAccountGateState(accountGateTransport, session, controller.signal)
      .then(async (state) => {
        if (controller.signal.aborted || generation !== operationGeneration.current) return;
        // A language chosen before the account was made — by an agent's
        // command (`leafen setup start --language`) or on the first screen,
        // which the server gave the account as it made it — finishes the step
        // as choosing it here does; the first screen's, kept here, where the
        // account has none. One that is hidden now (i18n/languages.ts) can't
        // be saved, so the step asks instead.
        const chosen = state.language?.languageOnboardingCompleted ? state.language.languagePreference : null;
        // The server says the account has its language: the first screen's
        // choice is spent (lib/firstRunLanguage.ts) — on the server's word,
        // not on this window's copy of an account's language alone, which a
        // sign-in kept from an earlier server at this address has too and
        // which spent the choice before that server said it knew nobody
        // (2026-11-27: the first setup asked the language again).
        if (chosen) forgetFirstRunLanguage();
        const hiddenChoice = Boolean(chosen) && !isSelectableLanguagePreference(chosen);
        const carried = chosen ? (hiddenChoice ? null : chosen) : isSelectableLanguagePreference(fresh) ? fresh : null;
        const twoStepAhead = state.twoStepRequired || state.twoStepConfirmRequired;
        if (freshAccount && carried && !state.mustChangePassword && !twoStepAhead) {
          void saveLanguage(carried as AccountLanguagePreference);
          return;
        }
        // An account without one — invited, or signed in to a server — is asked
        // its language here, in the app as in a browser, unless it was chosen
        // ahead (chosenAhead); the first administrator chose it on the
        // setup's first screen.
        const language = freshAccount && hiddenChoice ? "required" : await applyLanguageState(session.user.id, state);
        if (controller.signal.aborted || generation !== operationGeneration.current) return;
        if (language === "required" && chosenAhead && !state.mustChangePassword && !twoStepAhead) {
          void saveLanguage(selectedLanguage);
          return;
        }
        if (!state.mustChangePassword) forgetSignInPassword();
        setChoosing(state.choosePassword);
        // A reload brings the account's language: the gate stays as it is till then.
        if (language === "reloading") return;
        // Here, it stays for this load; one still to be chosen settles once chosen (goOn).
        if (language === "here") settleAccountLanguage();
        const nextLanguageRequired = language === "required" && !stepsAlone;
        setLanguageRequired(nextLanguageRequired);
        setTwoStepRequired(twoStepAhead);
        setTwoStepConfirm(state.twoStepConfirmRequired);
        if (heldAgain && (state.mustChangePassword || twoStepAhead)) {
          // The steps open again over an app that went on: nothing of the
          // last step's going on stays pressed.
          cleared.current = false;
          setBusy(false);
          dismissErrors();
        }
        setGate(state.mustChangePassword
          ? "password"
          : twoStepAhead ? "twoStep" : nextLanguageRequired ? "language" : "clear");
      });
    return () => {
      operationGeneration.current += 1;
      languageSubmission.current?.abort();
      controller.abort();
    };
  }, [cachedLanguage, chosenAhead, dismissErrors, fresh, freshAccount, heldAgain, session, stepsAlone, takenElsewhere]);

  // A language an agent chose from the terminal (`leafen setup language`)
  // finishes the step while it shows, as choosing it here does. It is looked
  // for only while an agent goes through
  // the first run by commands, as the server says (lib/firstRunSteps.ts
  // `follow`, read ahead as the account opens), and again as the person comes
  // back to the window, at once each time, as they come from that terminal (2026-11-13: the step read the language every two
  // seconds for anyone, about 25 reads a minute, with no agent at all). Then
  // one of the person's tabs in sight asks for all of them, and a tab behind
  // asks nothing (followAcrossTabs). The tab that read it finishes the step;
  // the person's other tabs, behind ones too, go where it went once it tells
  // them, as they do when the person chose in it (2026-11-13: tabs behind
  // stayed on the step for minutes after the tab in front went on).
  useEffect(() => {
    if (gate !== "language" || busy) return undefined;
    const userId = session.user.id;
    const topic = languageTopic(userId);
    let live = true;
    let stopAsking: (() => void) | null = null;
    const stopHearing = hearTabs(topic, (value, here) => {
      const language = value as LanguageWord | undefined;
      if (!language?.languageOnboardingCompleted || !isSelectableLanguagePreference(language.languagePreference)) return;
      const chosen = language.languagePreference as AccountLanguagePreference;
      if (language.settled) {
        if (!here) goOn(chosen, language.settled);
      } else if (here) void saveLanguage(chosen);
    });
    const follow = (state: FirstRunState) => {
      if (!live) return;
      if (state.follow && !stopAsking) {
        stopAsking = followAcrossTabs(topic, 2000,
          () => accountGateTransport.readLanguageState(session).then((language) => tellTabs(topic, language)),
          () => undefined, { now: true });
      } else if (!state.follow && stopAsking) {
        stopAsking();
        stopAsking = null;
      }
    };
    const look = () => { void firstRunSetupState(session).then(follow, () => undefined); };
    const stopFirstRun = hearFirstRun(userId, follow);
    const comeBack = () => { if (document.visibilityState === "visible") look(); };
    look();
    window.addEventListener("focus", comeBack);
    document.addEventListener("visibilitychange", comeBack);
    return () => {
      live = false;
      stopAsking?.();
      stopHearing();
      stopFirstRun();
      window.removeEventListener("focus", comeBack);
      document.removeEventListener("visibilitychange", comeBack);
    };
    // saveLanguage and goOn read the session they render with.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [busy, gate, session]);

  // The account's language: still to be chosen, brought by a reload, or here
  // (the page reads in it, switched in place where it didn't reload).
  async function applyLanguageState(userId: string, state: AuthenticatedAccountGateState): Promise<"here" | "required" | "reloading"> {
    const language = state.language;
    if (!language) return "here";
    if (!language.languageOnboardingCompleted || !language.languagePreference) return "required";
    return await applyAccountLanguage(userId, language.languagePreference) ? "here" : "reloading";
  }

  // Someone who can't change it now — another person's account, a wrong
  // temporary password — leaves, as the other sign-in screens let them.
  async function signOut() {
    const generation = ++operationGeneration.current;
    setBusy(true);
    setError("");
    if (!await stepSignOutAgreed(session)) {
      if (generation === operationGeneration.current) setBusy(false);
      return;
    }
    try {
      await revokeCurrentServerSession(api, session);
    } catch {
      // The server may keep the session; this browser forgets it either way.
    }
    if (generation !== operationGeneration.current) return;
    await clearSessionIfCurrent(session);
    onSession(loadSession());
  }

  function passwordTaken(nextSession: Session) {
    setConfirming(false);
    forgetSignInPassword();
    tellStepTaken(session.user.id);
    onSession(nextSession);
    if (twoStepRequired) setGate("twoStep");
    else if (languageRequired) languageTurn(nextSession);
    else setGate("clear");
  }

  async function submitPassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!passwordAcceptable(nextPassword)) {
      setRejectedField("next");
      setError(t("authGate:passwordTooShort"));
      return;
    }
    if (nextPassword !== confirmPassword) {
      setRejectedField("confirm");
      setError(t("authGate:passwordMismatch"));
      return;
    }
    const generation = ++operationGeneration.current;
    setBusy(true);
    setError("");
    try {
      const passwords = { newPassword: nextPassword, newPasswordConfirm: confirmPassword };
      const nextSession = choosing
        ? await accountPasswordService.choose(session, passwords)
        : await accountPasswordService.change(session, { currentPassword, ...passwords });
      if (generation === operationGeneration.current) passwordTaken(nextSession);
    } catch (caught) {
      if (generation !== operationGeneration.current) return;
      // The account has a passkey already: it is asked for first, over the step.
      if (choosing && errorField(caught, "code") === authErrorCodes.passwordSetConfirm) return setConfirming(true);
      // A wrong current password reads as that, not as a failed sign-in.
      setRejectedField(choosing ? "next" : "current");
      setError(productErrorMessage(caught, "accountSecurity.password"));
      // A handed-over password the server no longer takes is asked for.
      if (currentPasswordHanded) {
        forgetSignInPassword();
        setCurrentPasswordHanded(false);
        setCurrentPassword("");
      }
    } finally {
      if (generation === operationGeneration.current) setBusy(false);
    }
  }

  // `signedIn`: the account's sign-in now, which a password just changed replaces before the next render.
  async function saveLanguage(selectedLanguage: AccountLanguagePreference, signedIn: Session = session) {
    const generation = ++operationGeneration.current;
    languageSubmission.current?.abort();
    const controller = new AbortController();
    languageSubmission.current = controller;
    setBusy(true);
    setLanguageError(null);
    try {
      const resolved = resolvedLanguageForPreference(selectedLanguage);
      const initial = await prepareInitialWorkspace({ session: signedIn, language: resolved,
        requestId: initialWorkspaceRequest.current, signal: controller.signal,
        isCurrent: () => generation === operationGeneration.current });
      if (controller.signal.aborted || generation !== operationGeneration.current) return;
      await createAccountLanguageService(signedIn).save(selectedLanguage);
      if (generation !== operationGeneration.current) return;
      const settled = { page: initial.page?.id ?? null, restricted: initial.restricted, joinable: initial.joinable };
      tellTabs(languageTopic(session.user.id),
        { languagePreference: selectedLanguage, languageOnboardingCompleted: true, settled } satisfies LanguageWord);
      goOn(selectedLanguage, settled);
    } catch (caught) {
      if (generation === operationGeneration.current && changeGoesElsewhere(caught)) {
        // A standby takes no change of its own, and is opened as its primary is
        // lost: the language is this browser's alone, and the way on is open.
        goOn(selectedLanguage, { page: null, restricted: false, joinable: false });
      } else if (generation === operationGeneration.current) {
        // Said as the step's own work, saving the account's language — the
        // person is signed in, so never as a sign-in that failed (it told
        // them to log in again).
        setLanguageError(productErrorLine(caught, "accountLanguage.save"));
        // A language carried from the first start that couldn't be saved is chosen here.
        setLanguageRequired(true);
        setGate("language");
      }
    } finally {
      if (generation === operationGeneration.current && !cleared.current) setBusy(false);
    }
  }

  // The language step's turn: one chosen ahead is saved without it, the account loading meanwhile.
  function languageTurn(signedIn: Session = session) {
    if (!chosenAhead) return setGate("language");
    setGate("checking");
    void saveLanguage(selectedLanguage, signedIn);
  }

  // The step done, in this tab or another of the person's: on to where it went.
  function goOn(language: AccountLanguagePreference, settled: Settled) {
    if (cleared.current) return;
    operationGeneration.current += 1;
    // The account has its language now: the first screen's choice is spent.
    forgetFirstRunLanguage();
    // An address the person came by — an invite link's page to answer
    // (components/join), a page, an app — stays as it asked (2026-10-20: a
    // name-only join landed in a new workspace of their own instead).
    openSettled(settled);
    // The step stays up, still busy, until the product is ready
    // (AuthenticatedSession), which comes in the language chosen: while a
    // reload brings it, nothing behind draws or names the window in the one
    // the page had (2026-11-19: the next step's Korean title showed, kept
    // through the reload, for half a second after English was chosen).
    cleared.current = true;
    setBusy(true);
    void applyAccountLanguage(session.user.id, language).then((here) => {
      if (!here) return;
      settleAccountLanguage();
      startTransition(() => setGate("clear"));
    });
  }

  if (gate === "clear" && !stepsAlone) return <>{children}</>;
  if (gate === "checking" || gate === "clear") return <ProductLoadingScreen source="auth" />;

  // An organization asking for a password and 2-step verification: turned on
  // or this sign-in confirmed with its code, the steps go on.
  if (gate === "twoStep") {
    return <TwoStepEnrolmentStep session={session} confirm={twoStepConfirm} onSignOut={() => void signOut()}
      onDone={() => { tellStepTaken(session.user.id); setTwoStepRequired(false); if (languageRequired) languageTurn(); else setGate("clear"); }} />;
  }

  if (gate === "password") {
    return (
      <main className={styles.screen}>
        <section className={styles.panel} aria-busy={busy}>
          <LeafenBrand />
          <form className={styles.form} onSubmit={(event) => void submitPassword(event)} data-testid="must-change-password">
            <div className={styles.notice}>
              <strong>{t(choosing ? "authGate:choosePasswordTitle" : "authGate:mustChangeTitle")}</strong>
              <p>{heldParens(t(choosing ? twoStepRequired ? "authGate:choosePasswordAskedBody" : "authGate:choosePasswordBody"
                : currentPasswordHanded ? "authGate:mustChangeBodyHanded" : "authGate:mustChangeBody",
                { email: session.user.email }))}</p>
            </div>
            {currentPasswordHanded || choosing ? null : <>
              <label className={styles.label} htmlFor="must-change-current">{t("authGate:temporaryPassword")}</label>
              <input id="must-change-current" className={styles.input} type="password" autoComplete="current-password" value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} disabled={busy} required
                autoFocus={fieldFocusOnOpen()} {...rejection("current")} />
            </>}
            <label className={styles.label} htmlFor="must-change-next">{t("authGate:newPassword")}</label>
            <input id="must-change-next" className={styles.input} type="password" autoComplete="new-password" value={nextPassword} onChange={(event) => setNextPassword(event.target.value)} disabled={busy} required
              autoFocus={(currentPasswordHanded || choosing) && fieldFocusOnOpen()} {...rejection("next", "must-change-password-help")} />
            <p id="must-change-password-help" className={styles.fieldHelp}>{t("authGate:passwordRequirements", { count: authBounds.minimumPasswordLength })}</p>
            <label className={styles.label} htmlFor="must-change-confirm">{t("authGate:confirmPassword")}</label>
            <input id="must-change-confirm" className={styles.input} type="password" autoComplete="new-password" value={confirmPassword} onChange={(event) => setConfirmPassword(event.target.value)} disabled={busy} required
              {...rejection("confirm")} />
            <button className={styles.primary} type="submit" disabled={busy}>{t(choosing ? "authGate:choosePasswordCta" : "authGate:changePasswordCta")}</button>
            {error ? <p id="must-change-error" className={styles.error} role="alert" aria-live="assertive">{error}</p> : null}
            <button className={styles.linkButton} type="button" onClick={() => void signOut()} disabled={busy} data-must-change-sign-out>
              {t("authGate:signOutInstead")}
            </button>
          </form>
        </section>
        {confirming ? <FirstPasswordConfirm session={session} password={nextPassword} onBack={() => setConfirming(false)} onChosen={() => passwordTaken(session)} /> : null}
      </main>
    );
  }

  return (
    <LanguageStep value={selectedLanguage} recommended={recommendedLanguage} busy={busy} error={languageError ?? ""} testId="language-onboarding"
      onChange={setSelectedLanguage} onSubmit={() => void saveLanguage(selectedLanguage)} />
  );
}
