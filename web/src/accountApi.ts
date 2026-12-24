import type { Session } from "./types";
import type {
  AccountDeletionAccepted,
  AccountDeviceCode,
  AccountDeletionInput,
  AccountDeletionPreview,
  AccountEmailAddInput,
  AccountEmailConfirmInput,
  AccountEmailMutationInput,
  AccountEmailPending,
  AccountEmailState,
  AccountLanguagePreference,
  AccountLanguageState,
  AccountPasswordChangeInput,
  AccountPasswordRemovalInput,
  AccountPasswordSetInput,
  AccountPasswordState,
  AccountProfile,
  AccountProfileMutationInput,
  AccountProfileMutationResponse,
  AccountReauthMailSent,
  AccountReauthSSOBegun,
  AccountReauthState,
  AuthAccepted,
  PasswordResetConfirmResult,
  AuthAppSignIn,
  AuthAppSignInInput,
  AuthMFAChallenge,
  AuthMFAChallengeInput,
  AuthMFAConfirmInput,
  AuthMFAEnrollment,
  AuthMFARecoveryCodes,
  AuthMFARecoveryInput,
  AuthMFARevalidationInput,
  AuthMFAState,
  AuthProviderChoice,
  AuthProviderChoiceWay,
  AuthProviderList,
  AuthSession,
  LoginInput,
  PasskeyCeremony,
  RegistrationVerification,
  SignupInvitation,
} from "./authWire.generated";
import { API_ROOT, request } from "./apiTransport";
import type { SSOFind } from "./enterpriseSAMLWire.generated";
import { serverPath } from "./lib/serverOrigin";
import { keepStartScreen } from "./lib/startScreenKept";

// How long an answer of the account's state serves the other parts of the
// start that ask for it, as an answer of the first run's steps does.
const ACCOUNT_STATE_SERVES_MS = 2000;
// How long the profile's answer serves those asking for it at the same start.
const ACCOUNT_PROFILE_SERVES_MS = 2000;

export function createAccountApi() {
  return {
    readAccountEmails: (session: Session, signal?: AbortSignal) => request<AccountEmailState>("/account/emails", { signal }, session),
    // A server that sends no mail adds it at once and answers with the addresses.
    addAccountEmail: (session: Session, input: AccountEmailAddInput, signal?: AbortSignal) => request<AccountEmailPending | AccountEmailState>(
      "/account/emails", { method: "POST", body: JSON.stringify(input), signal }, session,
    ),
    confirmAccountEmail: (session: Session, input: AccountEmailConfirmInput, signal?: AbortSignal) => request<AccountEmailState>(
      "/account/emails/confirm", { method: "POST", body: JSON.stringify(input), signal }, session,
    ),
    promoteAccountEmail: (session: Session, input: AccountEmailMutationInput, signal?: AbortSignal) => request<AccountEmailState>(
      "/account/emails/primary", { method: "PUT", body: JSON.stringify(input), signal }, session,
    ),
    removeAccountEmail: (session: Session, input: AccountEmailMutationInput, signal?: AbortSignal) => request<AccountEmailState>(
      "/account/emails", { method: "DELETE", body: JSON.stringify(input), signal }, session,
    ),
    signupInvitation: (token: string) => request<SignupInvitation>(
      "/auth/signup-invitation", { method: "POST", body: JSON.stringify({ token }) },
    ),
    // An email invitation the signed-in account holds the address of, or a service's own (components/auth/takeSignupInvitation.ts).
    takeSignupInvitation: (session: Session, token: string, withoutEmail = false) => request<{ workspaceId: string; pageId?: string; place?: string }>(
      "/auth/invitation/take", { method: "POST", body: JSON.stringify({ token, ...(withoutEmail ? { withoutEmail } : {}) }) }, session,
    ),
    createAccount: (email: string, password: string, name: string, invitation = "") =>
      request<Session | RegistrationVerification>(
        "/auth/register",
        { method: "POST", body: JSON.stringify({ email, password, name, ...(invitation ? { invitation } : {}) }) },
      ),
    login: (
      email: string,
      password: string,
      options: Pick<LoginInput, "requestId" | "replaceOldestSession">,
    ) => request<Session | AuthMFAChallenge>("/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password, ...options }),
    }),
    authProviders: () => request<AuthProviderList>("/auth/providers"),
    authProviderStartURL: (provider: string) => serverPath(
      `${API_ROOT}/auth/providers/${encodeURIComponent(provider)}/start`,
    ),
    authSAMLStartURL: (providerOrOrganization: string, redirect: string) => serverPath(
      `${API_ROOT}/auth/saml/${encodeURIComponent(providerOrOrganization)}/start`
      + `?redirect=${encodeURIComponent(redirect)}`,
    ),
    // A code an app's sign-in brought back goes with its PKCE verifier.
    // An account with 2-step verification is asked for its code next, as after its password.
    // An address another account holds unproven asks its person to choose first, and the way
    // chosen goes with the code; "account" with the session just made in that account
    // (components/auth/useProviderSignIn.ts). At the account's sign-in limit the code
    // stays unused, and replaceOldestSession ends its oldest sign-in for this one.
    exchangeAuthProvider: (code: string, verifier?: string, choice?: AuthProviderChoiceWay, session?: Session, replaceOldestSession = false) =>
      request<Session | AuthMFAChallenge | AuthProviderChoice | void>("/auth/providers/exchange", {
        method: "POST", body: JSON.stringify({ code, ...(verifier ? { verifier } : {}), ...(choice ? { choice } : {}), ...(replaceOldestSession ? { replaceOldestSession } : {}) }),
      }, session),
    // A work email's company sign-in, by its domain (organization/enterprise_saml_find.go).
    findCompanySignIn: (email: string) => request<SSOFind>(
      "/auth/saml/find", { method: "POST", body: JSON.stringify({ email }) },
    ),
    exchangeSAMLCompletion: (code: string, verifier?: string, choice?: AuthProviderChoiceWay, session?: Session, replaceOldestSession = false) =>
      request<Session | AuthProviderChoice | void>("/auth/saml/exchange", {
        method: "POST", body: JSON.stringify({ code, ...(verifier ? { verifier } : {}), ...(choice ? { choice } : {}), ...(replaceOldestSession ? { replaceOldestSession } : {}) }),
      }, session),
    // The sign-in page asks the server to show its administrator a one-time
    // code in its own log while none has it open; it answers whether one is
    // shown there, never the code (administrator_sign_in_code.go).
    askAdministratorSignInCode: () => request<{ shown: boolean }>("/auth/administrator-code", { method: "POST" }),
    exchangeLocalOwnerCapability: (code: string) => request<Session>(
      "/local-owner/session", { method: "POST", body: JSON.stringify({ code }) },
    ),
    // An invitation opened: a name, and this device is in (auth_invitation_join.go).
    // withoutEmail: the account using its address isn't the person's (invited_address_said.go).
    joinWithInvitation: (invitation: string, name: string, withoutEmail = false) => request<Session>(
      "/auth/invitation/join", { method: "POST", body: JSON.stringify({ invitation, name, ...(withoutEmail ? { withoutEmail } : {}) }) },
    ),
    settleLocalOwner: (session: Session, code: string) => request<void>(
      "/local-owner/settled", { method: "POST", body: JSON.stringify({ code }) }, session,
    ),
    requestEmailVerification: (email: string) => request<AuthAccepted>(
      "/auth/verification/request", { method: "POST", body: JSON.stringify({ email }) },
    ),
    confirmEmailVerification: (token: string) => request<Session>(
      "/auth/verification/confirm", { method: "POST", body: JSON.stringify({ token }) },
    ),
    requestPasswordReset: (email: string) => request<AuthAccepted>(
      "/auth/password-reset/request", { method: "POST", body: JSON.stringify({ email }) },
    ),
    /** Whether a reset link can still be used, without using it. */
    checkPasswordReset: (token: string) => request<void>(
      "/auth/password-reset/check", { method: "POST", body: JSON.stringify({ token }) },
    ),
    confirmPasswordReset: (token: string, password: string, passwordConfirm: string) => request<PasswordResetConfirmResult>(
      "/auth/password-reset/confirm",
      { method: "POST", body: JSON.stringify({ token, password, passwordConfirm }) },
    ),
    changeAccountPassword: (session: Session, input: AccountPasswordChangeInput) => request<Session>(
      "/account/password", { method: "PUT", body: JSON.stringify(input) }, session,
    ),
    // A password for an account whose person knows none, and forgetting it (account_password.go).
    setAccountPassword: (session: Session, input: AccountPasswordSetInput) => request<void>(
      "/account/password", { method: "POST", body: JSON.stringify(input) }, session,
    ),
    forgetAccountPassword: (session: Session, input: AccountPasswordRemovalInput) => request<void>(
      "/account/password", { method: "DELETE", body: JSON.stringify(input) }, session,
    ),
    // What the account can prove it is its person with here, and a passkey's prompt to prove it for one action (the server's reauth.go).
    readAccountReauth: (session: Session, signal?: AbortSignal) => request<AccountReauthState>(
      "/account/reauth", { signal }, session,
    ),
    beginAccountReauthPasskey: (session: Session, action: string, signal?: AbortSignal) => request<PasskeyCeremony>(
      "/account/reauth/passkey", { method: "POST", body: JSON.stringify({ action }), signal }, session,
    ),
    // The company's login of an account a company made, gone through again for one action (the server's reauth_sso.go).
    beginAccountReauthSSO: (session: Session, action: string, signal?: AbortSignal) => request<AccountReauthSSOBegun>(
      "/account/reauth/sso", { method: "POST", body: JSON.stringify({ action }), signal }, session,
    ),
    // A code mailed to the account's own address, for its first password or passkey alone (the server's person_check_mail.go).
    sendAccountReauthMail: (session: Session, action: string, signal?: AbortSignal) => request<AccountReauthMailSent>(
      "/account/reauth/mail", { method: "POST", body: JSON.stringify({ action }), signal }, session,
    ),
    // Whoever asks, whether the person administers the server is kept as just said for the start screen's first picture.
    // The steps a sign-in owes and the workspace's screen behind them read it
    // as they open, a moment apart — at the pages' entrance the screen just
    // after the steps' read was answered, beside the list it waits for: they
    // share the one read, out and for a moment after, as the first run's steps
    // are shared (lib/firstRunSteps.ts, lib/sameTaskReads.ts).
    readAccountState: (session: Session, signal?: AbortSignal) => request<AccountPasswordState>(
      "/account/state", { signal }, session, { shareWhileOut: true, answerServesMs: ACCOUNT_STATE_SERVES_MS },
    ).then((state) => {
      keepStartScreen(session.user.id, { administrator: state.administrator === true });
      return state;
    }),
    // The release the server runs, which the desktop app compares with its own (lib/serverNewerThanApp.ts).
    readServerRelease: (session: Session, signal?: AbortSignal) => request<{ release: string }>(
      "/server-release", { signal }, session,
    ),
    readAccountDeletion: (session: Session, signal?: AbortSignal) => request<AccountDeletionPreview>(
      "/account/deletion", { signal }, session,
    ),
    deleteAccount: (session: Session, input: AccountDeletionInput) => request<AccountDeletionAccepted>(
      "/account/deletion", { method: "POST", body: JSON.stringify(input) }, session,
    ),
    listAuthSessions: (session: Session, signal?: AbortSignal) => request<AuthSession[]>(
      "/account/sessions", { signal }, session,
    ),
    revokeAuthSession: (session: Session, sessionId: string) => request<void>(
      `/account/sessions/${encodeURIComponent(sessionId)}`,
      { method: "DELETE" },
      session,
    ),
    // The asking sign-in confirmed with a 2-step code, and the account's other sign-ins
    // without a second factor signed out, as a 2-step policy may ask.
    confirmSessionSecondFactor: (session: Session, code: string) => request<void>(
      "/account/sessions/current/second-factor", { method: "POST", body: JSON.stringify({ code }) }, session,
    ),
    revokeSessionsWithoutSecondFactor: (session: Session) => request<void>(
      "/account/sessions/without-second-factor/revoke", { method: "POST" }, session,
    ),
    // A one-time code (and its QR address) for another device to join this account.
    createDeviceCode: (session: Session) => request<AccountDeviceCode>(
      "/account/device-codes", { method: "POST" }, session,
    ),
    cancelDeviceCode: (session: Session, codeId: string) => request<void>(
      `/account/device-codes/${encodeURIComponent(codeId)}`, { method: "DELETE" }, session,
    ),
    // A device link's code, opened here: whether it is this person's own, ended if so.
    retireDeviceCode: (session: Session, code: string) => request<{ retired: boolean }>(
      "/account/device-codes/retire", { method: "POST", body: JSON.stringify({ code }) }, session,
    ),
    // At the account's sign-in limit, replaceOldestSession ends its oldest sign-in for this one.
    joinWithDeviceCode: (code: string, replaceOldestSession = false) => request<Session>(
      "/auth/device", { method: "POST", body: JSON.stringify(replaceOldestSession ? { code, replaceOldestSession } : { code }) },
    ),
    // An app signing in through this browser: its code goes to the app's return.
    registerAppByBrowser: (session: Session, input: AuthAppSignInInput) => request<AuthAppSignIn>(
      "/account/app-sign-in", { method: "POST", body: JSON.stringify(input) }, session,
    ),
    // At the account's sign-in limit the code stays unused, and
    // replaceOldestSession ends its oldest sign-in for this one.
    exchangeAppSignIn: (code: string, verifier: string, replaceOldestSession = false) => request<Session>(
      "/auth/app-sign-in/exchange", { method: "POST", body: JSON.stringify({ code, verifier, ...(replaceOldestSession ? { replaceOldestSession } : {}) }) },
    ),
    readAccountMFA: (session: Session, signal?: AbortSignal) => request<AuthMFAState>(
      "/account/mfa", { signal }, session,
    ),
    enrollAccountTOTP: (session: Session) => request<AuthMFAEnrollment>(
      "/account/mfa/totp/enroll", { method: "POST" }, session,
    ),
    confirmAccountTOTP: (session: Session, input: AuthMFAConfirmInput) => request<AuthMFAState>(
      "/account/mfa/totp/confirm", { method: "POST", body: JSON.stringify(input) }, session,
    ),
    disableAccountTOTP: (session: Session, input: AuthMFARevalidationInput) => request<void>(
      "/account/mfa/totp", { method: "DELETE", body: JSON.stringify(input) }, session,
    ),
    regenerateAccountMFARecoveryCodes: (
      session: Session,
      input: AuthMFARevalidationInput,
    ) => request<AuthMFARecoveryCodes>(
      "/account/mfa/recovery-codes", { method: "POST", body: JSON.stringify(input) }, session,
    ),
    completeTOTPChallenge: (input: AuthMFAChallengeInput) => request<Session>(
      "/auth/mfa/totp", { method: "POST", body: JSON.stringify(input) },
    ),
    completeRecoveryChallenge: (input: AuthMFARecoveryInput) => request<Session>(
      "/auth/mfa/recovery", { method: "POST", body: JSON.stringify(input) },
    ),
    /** The order the person dragged their workspaces to in the workspace menu, on every device (account_workspace_order.go). */
    readWorkspaceOrder: (session: Session, signal?: AbortSignal) => request<{ workspaceIds: string[] }>(
      "/account/workspace-order", { signal }, session,
    ),
    saveWorkspaceOrder: (session: Session, workspaceIds: readonly string[]) => request<{ workspaceIds: string[] }>(
      "/account/workspace-order", { method: "PUT", body: JSON.stringify({ workspaceIds }) }, session,
    ),
    readAccountLanguage: (session: Session, signal?: AbortSignal) => request<AccountLanguageState>(
      "/account/language", { signal }, session,
    ),
    saveAccountLanguage: (session: Session, languagePreference: AccountLanguagePreference) =>
      request<AccountLanguageState>(
        "/account/language", { method: "PUT", body: JSON.stringify({ languagePreference }) }, session,
      ),
    // The app reads it as it opens, for the name and email its session holds
    // (useSessionProfileSync.ts), and the account's page opened there shows it
    // once its code is there, just after: they share the one read, as the
    // account's state is shared. Saving a change ends that.
    readAccountProfile: (session: Session, signal?: AbortSignal) => request<AccountProfile>(
      "/account/profile", { signal }, session, { shareWhileOut: true, answerServesMs: ACCOUNT_PROFILE_SERVES_MS },
    ),
    saveAccountProfile: (
      session: Session,
      input: AccountProfileMutationInput,
      signal?: AbortSignal,
    ) => request<AccountProfileMutationResponse>(
      "/account/profile", { method: "PATCH", body: JSON.stringify(input), signal }, session,
    ),
    /** Keeps a photo with the account and answers its address, to save as the profile's picture. */
    uploadAccountPhoto: (session: Session, photo: Blob, signal?: AbortSignal) => request<{ avatar: string }>(
      "/account/avatar-photo", { method: "POST", body: photo, headers: { "content-type": photo.type }, signal }, session,
    ),
  };
}
