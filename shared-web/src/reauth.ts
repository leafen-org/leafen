// Right before what can't be taken back, a service has its person prove again
// that it is them: with their password, a passkey or a 2-step verification
// code, or, for an account with none of them, the server's name typed. The
// server checks it (internal/app/reauth.go) and gives a proof for that one
// action, good once within five minutes, which goes with the request it is
// for in REAUTH_HEADER; the service's server takes it there
// (account.Checks.TakeReauth) and refuses one without it as REAUTH_REQUIRED.
// Going into a place that holds a whole organization — its admin console —
// asks the same of an account that has one of those ways, and nothing of one
// that has none (account.Checks.TakeReauthToOpen, the window's opens).
//
// reauthWindow.ts asks it all in a window of its own:
//
//	const proof = await askReauth({ action: "messenger.workspace.delete:T0123", title: …, confirm: …, danger: true });
//	if (proof === null) return; // closed
//	await fetchSignedIn(path, { method: "POST", headers: { [REAUTH_HEADER]: proof }, body });
//
// A service that draws the fields in its own page asks here itself: the ways
// the person has (readReauthWays), then what they gave (proveReauth, or
// proveReauthByPasskey).
import {
  authErrorCodes, type AccountReauthInput, type AccountReauthProof, type AccountReauthState, type PasskeyCeremony,
} from "./authWire.generated";
import { answerPasskeyPrompt } from "./passkeyPrompt";
import { API_ROOT, fetchSignedIn } from "./signedInRequests";

/** The header a proof goes in with the request it is for (internal/account's ReauthHeader). */
export const REAUTH_HEADER = "x-leafen-reauth";
/** The code a service's refusal names when a request needs a proof (internal/account's ReauthRequired). */
export const REAUTH_REQUIRED = "reauth_required";

/**
 * The ways the person can prove it is them here, any one of which does; with
 * none of them, serverName is what they type, and passkeyElsewhere says their
 * passkeys work only at another address of the server.
 */
export type ReauthWays = AccountReauthState;
/** What the person typed: one of these. */
export type ReauthAnswer = { password: string } | { code: string } | { serverName: string };

/**
 * Why it wasn't proven: what was given is wrong; their passkeys are all for
 * another address; the account has no such way any more; too many tries,
 * with the seconds the server says to wait (waits); or the server couldn't
 * check, or be reached.
 */
export type ReauthRefusal = "wrong" | "elsewhere" | "missing" | "wait" | "failed" | "unreachable";
export class ReauthRefused extends Error {
  constructor(readonly why: ReauthRefusal, readonly waits = 0) {
    super(why);
  }
}

const refusals: Record<string, ReauthRefusal> = {
  [authErrorCodes.reauthRefused]: "wrong",
  [authErrorCodes.reauthNameMismatch]: "wrong",
  [authErrorCodes.reauthPasskeyElsewhere]: "elsewhere",
  [authErrorCodes.reauthWayMissing]: "missing",
};

async function ask<Answer>(path: string, body: unknown, signal?: AbortSignal): Promise<Answer> {
  const response = await fetchSignedIn(`${API_ROOT}/account/reauth${path}`, {
    signal, ...(body === undefined ? {} : { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) }),
  }).catch(() => { throw new ReauthRefused("unreachable"); });
  if (response.ok) return (await response.json()) as Answer;
  const refusal = (await response.json().catch(() => null)) as { error?: { code?: unknown } | null } | null;
  if (response.status === 429) throw new ReauthRefused("wait", Number(response.headers.get("retry-after")) || 0);
  throw new ReauthRefused(refusals[String(refusal?.error?.code)] ?? "failed");
}

/** The ways the person signed in here can prove it is them. */
export function readReauthWays(signal?: AbortSignal): Promise<ReauthWays> {
  return ask("", undefined, signal);
}

/** Has the server check what the person typed for an action: the proof, or ReauthRefused. */
export async function proveReauth(action: string, answer: ReauthAnswer): Promise<string> {
  const input: AccountReauthInput = { action, ...answer };
  return (await ask<AccountReauthProof>("", input)).proof;
}

/**
 * Has the person answer their passkey's prompt for an action: the proof,
 * ReauthRefused, or why the browser's prompt ended (passkeyPrompt.ts).
 */
export async function proveReauthByPasskey(action: string, signal: AbortSignal): Promise<string> {
  const begun = await ask<PasskeyCeremony>("/passkey", { action }, signal);
  const passkeyCredential = await answerPasskeyPrompt(begun.options, signal);
  const input: AccountReauthInput = { action, passkeyTicket: begun.ticket, passkeyCredential };
  return (await ask<AccountReauthProof>("", input, signal)).proof;
}
