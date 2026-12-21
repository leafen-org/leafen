// What someone a rule asking for 2-step verification keeps out still has to
// do, the same in every app on the server: Leafen asks that every session
// they are signed in with went through a second factor, so the one asking
// isn't told to turn 2-step verification on when it is on already. With it
// off, they turn it on; this sign-in without one confirms itself with a
// code; other sign-ins without one are signed out; with none left, they look
// again.
import type { AuthMFAState, AuthSession } from "./authWire.generated";
import { API_ROOT, fetchSignedIn } from "./signedInRequests";

/** A sign-in session as the account lists it: the second factor it went
 * through ("" or none for none), and whether it is the one asking. */
export type SessionFactor = { secondFactor?: string; current?: boolean };

export type SecondFactorStep = { kind: "turnOn" } | { kind: "confirm" } | { kind: "others"; count: number } | { kind: "retry" };

/** The step still missing, by whether 2-step verification is on and the account's sign-ins. */
export function secondFactorStep(twoStep: boolean, sessions: SessionFactor[]): SecondFactorStep {
  // A session with a second factor — a code, a passkey or its sign-in
  // provider's assurance — asks only that the others have one too.
  const bare = sessions.filter((item) => !item.secondFactor);
  if (bare.some((item) => item.current)) return twoStep ? { kind: "confirm" } : { kind: "turnOn" };
  if (bare.length) return { kind: "others", count: bare.length };
  return twoStep || sessions.some((item) => item.secondFactor === "provider") ? { kind: "retry" } : { kind: "turnOn" };
}

/** The step still missing for the one signed in on this page, read from the
 * account; null where it couldn't be read. */
export async function readSecondFactorStep(): Promise<SecondFactorStep | null> {
  const [mfa, sessions] = await Promise.all([
    fetchSignedIn(`${API_ROOT}/account/mfa`).then((answer) => (answer.ok ? (answer.json() as Promise<AuthMFAState>) : null)),
    fetchSignedIn(`${API_ROOT}/account/sessions`).then((answer) => (answer.ok ? (answer.json() as Promise<AuthSession[]>) : null)),
  ]).catch(() => [null, null] as const);
  if (!mfa || !sessions) return null;
  return secondFactorStep(mfa.factors.some((factor) => factor.verified), sessions);
}

/** This sign-in confirmed with a code of the authenticator app's; whether it was. */
export async function confirmSecondFactor(code: string): Promise<boolean> {
  const answer = await fetchSignedIn(`${API_ROOT}/account/sessions/current/second-factor`, { method: "POST", body: JSON.stringify({ code }) }).catch(() => null);
  return Boolean(answer?.ok);
}

/** The account's sign-ins without a second factor signed out; whether they were. */
export async function signOutWithoutSecondFactor(): Promise<boolean> {
  const answer = await fetchSignedIn(`${API_ROOT}/account/sessions/without-second-factor/revoke`, { method: "POST" }).catch(() => null);
  return Boolean(answer?.ok);
}
