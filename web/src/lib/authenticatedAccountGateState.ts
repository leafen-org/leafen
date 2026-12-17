import type {
  AccountLanguageState,
  AccountPasswordState,
  Session,
} from "@/authWire.generated";

export interface AuthenticatedAccountGateTransport {
  readPasswordState(session: Session, signal?: AbortSignal): Promise<AccountPasswordState>;
  readLanguageState(session: Session, signal?: AbortSignal): Promise<AccountLanguageState>;
  /** Whether the server takes no changes of its own now: a standby, one whose data moved, a paused primary. */
  takesNoChanges(): Promise<boolean>;
}

export interface AuthenticatedAccountGateState {
  mustChangePassword: boolean;
  // Nobody knows the account's password: an administrator made the account
  // or reset it and handed its link, so its person chooses one, with no
  // current one to type (administrator_account_links.go).
  choosePassword: boolean;
  // An organization asks its members to log in with a password and 2-step
  // verification, and this one has no 2-step verification: they turn it on
  // before going on (internal/app/account_two_step_enrolment.go).
  twoStepRequired: boolean;
  // It is on, and this sign-in — a device joined with a code — hasn't shown
  // its code: they confirm it with the authenticator's code before going on.
  twoStepConfirmRequired: boolean;
  language: AccountLanguageState | null;
}

export async function readAuthenticatedAccountGateState(
  transport: AuthenticatedAccountGateTransport,
  session: Session,
  signal?: AbortSignal,
): Promise<AuthenticatedAccountGateState> {
  const [password, language] = await Promise.allSettled([
    transport.readPasswordState(session, signal),
    transport.readLanguageState(session, signal),
  ]);
  const state: AuthenticatedAccountGateState = {
    mustChangePassword: password.status === "fulfilled"
      ? password.value.mustChangePassword
      : false,
    choosePassword: password.status === "fulfilled"
      ? password.value.mustChangePassword && !password.value.passwordSet
      : false,
    twoStepRequired: password.status === "fulfilled" ? password.value.twoStepRequired === true : false,
    twoStepConfirmRequired: password.status === "fulfilled" ? password.value.twoStepConfirmRequired === true : false,
    language: language.status === "fulfilled" ? language.value : null,
  };
  return withoutStepsNotKept(transport, state);
}

// A step the server can't keep isn't asked: a standby, a server whose data
// moved and a paused primary refuse what it makes — the first workspace the
// language is chosen for, a new password for the temporary one — and whoever
// signs in there comes to look after the pair, so a step that never ended shut
// them out just when the primary was down. It is asked at the next sign-in to
// a server that keeps it. What the server itself holds a sign-in to stays: a
// password nobody has chosen yet, 2-step verification.
async function withoutStepsNotKept(transport: AuthenticatedAccountGateTransport, state: AuthenticatedAccountGateState) {
  const password = state.mustChangePassword && !state.choosePassword;
  const language = state.language !== null && !(state.language.languageOnboardingCompleted && state.language.languagePreference);
  if (!(password || language) || !await transport.takesNoChanges().catch(() => false)) return state;
  return { ...state, mustChangePassword: state.choosePassword, language: language ? null : state.language };
}
