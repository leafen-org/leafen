// The messenger's screens call the same Web API a bot calls
// (/messenger/api/<method>), signed in as the person the server's common
// sign-in made: every answer is a JSON object whose "ok" says whether the call
// worked and whose "error" names what went wrong.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { REAUTH_HEADER } from "@leafen/shared-web/reauth";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";

import type { ChatAnswers } from "./chatWire.generated";
import type { ConversationsAnswers } from "./conversationsWire.generated";
import type { MessagesAnswers } from "./messagesWire.generated";
import { whenPageStays } from "./pageGoing";

export type SlackAnswer = { ok: true; [field: string]: unknown } | { ok: false; error: string; [field: string]: unknown };

// The calls whose answers haven't come yet.
const going = new Set<Promise<SlackAnswer>>();

/** Why the reader is kept out of the messenger for now: the workspace asks
 * for a second factor they haven't set up, their access is paused, or they
 * were deactivated. */
export type KeptOut = "two_factor_setup_required" | "access_paused" | "account_inactive";

// Whether a call's refusal says the reader is kept out: account_inactive
// does where the call asks of the reader alone (elsewhere it may be of
// someone it names).
function keeps(method: string, error: string): error is KeptOut {
  if (method === "admin.rules.set") return false;
  return error === "two_factor_setup_required" || error === "access_paused" || (error === "account_inactive" && (method === "auth.test" || method === "rtm.connect"));
}

// What hears that the reader is kept out (KeptOutWall.tsx).
let keptOut: ((why: KeptOut) => void) | null = null;

/** Hears a call refused because the reader is kept out for now. */
export function onKeptOut(hear: (why: KeptOut) => void) {
  keptOut = hear;
}

/** What the methods a contract writes answer besides ok, by their names
 * (contracts/messenger-*-wire.json). */
export type Contracted = ConversationsAnswers & MessagesAnswers & ChatAnswers;

/** A contracted method's answer: what it answers when it worked, its
 * refusal when not. */
export type Answered<Fields> = ({ ok: true } & Fields) | { ok: false; error: string; [field: string]: unknown };

export function callMethod<Method extends keyof Contracted>(method: Method, args?: Record<string, string> | FormData): Promise<Answered<Contracted[Method]>>;
export function callMethod(method: string, args?: Record<string, string> | FormData): Promise<SlackAnswer>;
export function callMethod(method: string, args: Record<string, string> | FormData = {}): Promise<SlackAnswer> {
  const call = ask(method, args).then((answer) => {
    if (!answer.ok && keeps(method, answer.error)) keptOut?.(answer.error);
    return answer;
  });
  going.add(call);
  void call.then(() => going.delete(call));
  return call;
}

/** A call that goes with a proof that the person is who they are
 * (shared-web/reauthWindow), as what can't be taken back asks for. */
export function callProven(method: string, args: Record<string, string>, proof: string): Promise<SlackAnswer> {
  return ask(method, args, { [REAUTH_HEADER]: proof });
}

/** Whether a call made here waits for its answer. */
export function waiting(): boolean {
  return going.size > 0;
}

/** Every call made until now answered, however it went. */
export async function settled(): Promise<true> {
  await Promise.all(going);
  return true;
}

async function ask(method: string, args: Record<string, string> | FormData, headers: Record<string, string> = {}): Promise<SlackAnswer> {
  let response: Response;
  const signedIn = loadSession()?.token;
  try {
    // A form with a file (a photo) goes as multipart, the rest as a plain form.
    response = await fetchSignedIn(`/messenger/api/${encodeURIComponent(method)}`, {
      method: "POST",
      ...(args instanceof FormData
        ? { headers, body: args }
        : { headers: { "Content-Type": "application/x-www-form-urlencoded", ...headers }, body: new URLSearchParams(args) }),
    });
  } catch {
    // No answer at all (the network down): an answer saying so, never a
    // thrown error a screen doesn't catch. One the browser cut off as the
    // page was left is said only if the page stays after all.
    await whenPageStays();
    return { ok: false, error: "network" };
  }
  if (!response.ok) return { ok: false, error: `http_${response.status}` };
  try {
    const answer = (await response.json()) as SlackAnswer;
    // The call came as no one's: the server doesn't read the sign-in kept
    // here as anyone's, so the person signs in anew and comes back here
    // (signed in again meanwhile, here or in another tab, the page goes on).
    if (!answer.ok && answer.error === "not_authed" && signedIn && loadSession()?.token === signedIn) leaveForSignIn();
    return answer;
  } catch {
    await whenPageStays();
    return { ok: false, error: "network" };
  }
}

/** The fields of a contracted method's answer that hold lists. */
type Lists<Fields> = { [Field in keyof Fields]-?: NonNullable<Fields[Field]> extends readonly unknown[] ? Field : never }[keyof Fields];

/** The list an answer carries in a field — null when the call failed, so a
 * failure is never shown as an empty list. A contracted method's is as its
 * contract writes it. */
export function list<Fields, Field extends Lists<Fields>>(answer: Answered<Fields>, field: Field): NonNullable<Fields[Field]> | null;
export function list<T>(answer: SlackAnswer, field: string): T[] | null;
export function list<T>(answer: SlackAnswer, field: string): T[] | null {
  if (!answer.ok) return null;
  return Array.isArray(answer[field]) ? (answer[field] as T[]) : [];
}

/** Where the next page of a paged answer starts, "" when it was the last. */
/** Where a list goes on, as the answer's response_metadata names it ("" at
 * its end), whether or not it says has_more. */
export function cursorOf(answer: SlackAnswer): string {
  const meta = answer.ok ? (answer.response_metadata as { next_cursor?: string } | undefined) : undefined;
  return meta?.next_cursor ?? "";
}

export function nextCursor(answer: SlackAnswer): string {
  if (!answer.ok || answer.has_more !== true) return "";
  const meta = answer.response_metadata as { next_cursor?: string } | undefined;
  return meta?.next_cursor ?? "";
}

/** What went wrong with a call, null when it worked. */
export function failure(answer: SlackAnswer): string | null {
  return answer.ok ? null : answer.error;
}

/** The longest text a message may hold, as Slack's. */
export const MAX_TEXT = 40000;

/** A live connection's address the server gave, at the address this page is
 * open at — a server is reached by more than the one it calls its own, and a
 * browser is let in only at the page's. The page's also decides ws or wss:
 * the server sees the request as it arrives, which behind a proxy that ends
 * TLS is plain. */
export function socketHere(given: string): URL {
  const { pathname, search } = new URL(given);
  const address = new URL(pathname + search, window.location.href);
  address.protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return address;
}
