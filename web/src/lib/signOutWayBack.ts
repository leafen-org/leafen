import { api } from "@/api";
import type { Session } from "@/types";
import { within } from "../../../shared-web/src/withinTime";

// How long whoever signs out waits for the server to say it: past that it is unread.
const ANSWER_MS = 5_000;

/**
 * What signing out of this browser says of the way back in: nothing (it goes
 * at once), "none" — the server's account state says the account has no way
 * back without this browser (account_way_back.go: no password with an email,
 * no reset link the server mails, no passkey or sign-in provider, no other
 * device signed in, not the server's administrator) — or "unread": the
 * server could not be asked, as when the browser is offline. Unread, it asks
 * as it did when only an email was known (when the account has none), but
 * says only that the way back could not be checked: another device, an agent
 * or the administrator role may still let the account in.
 */
export type SignOutWayBackAsk = "none" | "unread" | null;

export async function signOutAsks(session: Session, accountEmail: string | undefined): Promise<SignOutWayBackAsk> {
  try {
    return (await within(api.readAccountState(session), ANSWER_MS, "The server didn't say the way back in time.")).wayBack ? null : "none";
  } catch {
    return accountEmail ? null : "unread";
  }
}
