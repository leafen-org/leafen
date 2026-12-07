/**
 * The steps of the sign-in screen (AuthGateScreen.tsx), apart from the
 * checks it opens with (authGateStart.ts).
 */
export type AuthGateStep =
  | "setup"
  // The ways to sign in: a signed-in device's code first, an agent's
  // approval right under it, then email and passkey (SignInWays.tsx).
  | "signin"
  // A code for the person's agent to approve, this browser signing in (AgentSignInStep.tsx).
  | "agent"
  // The email and password of a backup sign-in (2026-10-20).
  | "email"
  | "signup"
  | "mfa"
  | "verification-sent"
  | "password-reset-request"
  | "password-reset"
  | "auth-action-result"
  // A code another signed-in device shows, to join it (account_device_codes.go).
  | "device-code"
  // An invitation opened: a name, and in (auth_invitation_join.go).
  | "invitation"
  // A work email that finds its company's sign-in (CompanySignIn.tsx).
  | "company";
