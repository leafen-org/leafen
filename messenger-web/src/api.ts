// The messenger's screens call the same Web API a bot calls
// (/messenger/api/<method>), signed in as the person the server's common
// sign-in made: every answer is a JSON object whose "ok" says whether the call
// worked and whose "error" names what went wrong.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { REAUTH_HEADER } from "@leafen/shared-web/reauth";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { readShowingFileNames } from "@leafen/shared-web/fileNames";

import type { AppConnectionsAnswers } from "./appConnectionsWire.generated";
import type { AppsAnswers } from "./appsWire.generated";
import type { AssistantAnswers } from "./assistantWire.generated";
import type { BookmarksAnswers } from "./bookmarksWire.generated";
import type { CanvasesAnswers } from "./canvasesWire.generated";
import type { ChatAnswers } from "./chatWire.generated";
import type { ClientAnswers } from "./clientWire.generated";
import type { ConnectAnswers } from "./connectWire.generated";
import type { ConversationsAnswers } from "./conversationsWire.generated";
import type { DndAnswers } from "./dndWire.generated";
import type { DraftsAnswers } from "./draftsWire.generated";
import type { EmojiAnswers } from "./emojiWire.generated";
import type { ExternalAuthAnswers } from "./externalAuthWire.generated";
import type { FilesAnswers } from "./filesWire.generated";
import type { HostingAnswers } from "./hostingWire.generated";
import type { InteractionsAnswers } from "./interactionsWire.generated";
import type { InvitesAnswers } from "./invitesWire.generated";
import type { LinksAnswers } from "./linksWire.generated";
import type { ListsAnswers } from "./listsWire.generated";
import type { MessagesAnswers } from "./messagesWire.generated";
import type { PinsAnswers } from "./pinsWire.generated";
import type { PrefsAnswers } from "./prefsWire.generated";
import type { PresenceAnswers } from "./presenceWire.generated";
import type { ReactionsAnswers } from "./reactionsWire.generated";
import type { RemindersAnswers } from "./remindersWire.generated";
import type { SearchAnswers } from "./searchWire.generated";
import type { SectionsAnswers } from "./sectionsWire.generated";
import type { StarsAnswers } from "./starsWire.generated";
import type { StatusesAnswers } from "./statusesWire.generated";
import type { TabsAnswers } from "./tabsWire.generated";
import type { TeamAnswers } from "./teamWire.generated";
import type { TodosAnswers } from "./todosWire.generated";
import type { UsergroupsAnswers } from "./usergroupsWire.generated";
import type { UsersAnswers } from "./usersWire.generated";
import type { WorkflowsAnswers } from "./workflowsWire.generated";
import { whenPageStays } from "./pageGoing";

export type SlackAnswer = { ok: true; [field: string]: unknown } | { ok: false; error: string; [field: string]: unknown };

// Whose page this is: who was signed in as it opened. A page is one person's
// till it goes (main.tsx opens it anew as another signs in), and what it
// still does as it closes — a box keeping its draft, what was pressed last —
// is theirs.
let reader = "";

/** Says whose page this is, as it opens. */
export function pageIsOf(id: string): void {
  reader = id;
}

/** Who reads and writes on this page. */
export const pageReader = (): string => reader || (loadSession()?.user.id ?? "");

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
export type Contracted = ConversationsAnswers & MessagesAnswers & ChatAnswers & PinsAnswers & ReactionsAnswers & StarsAnswers & DndAnswers
  & PresenceAnswers & UsergroupsAnswers & TeamAnswers & EmojiAnswers & BookmarksAnswers & DraftsAnswers & TodosAnswers & RemindersAnswers
  & ClientAnswers & LinksAnswers & SearchAnswers & UsersAnswers & PrefsAnswers
  & SectionsAnswers & StatusesAnswers & InvitesAnswers & FilesAnswers & TabsAnswers & ConnectAnswers & ListsAnswers & CanvasesAnswers
  & WorkflowsAnswers & AppConnectionsAnswers & AppsAnswers & InteractionsAnswers & AssistantAnswers & HostingAnswers & ExternalAuthAnswers;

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

/** A call made as the page goes: the browser sees it through after, and nobody hears its answer. */
export function callLeaving(method: string, args: Record<string, string>): void {
  const init: RequestInit = { method: "POST", keepalive: true, headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: new URLSearchParams(args) };
  void fetchSignedIn(`/messenger/api/${encodeURIComponent(method)}`, init).catch(() => undefined);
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

/**
 * An answer's or an event's JSON, each file it tells of — any object with a
 * name and a MIME type — named as its name shows (readShowingFileNames):
 * a name kept before the rule every file name is kept by is shown and said
 * by it too, wherever a screen takes it from.
 */
export function readMessengerAnswer(text: string): unknown {
  return readShowingFileNames(text, (one) => typeof one.mimetype === "string" && typeof one.name === "string", MESSENGER_FILE_NAMES);
}
const MESSENGER_FILE_NAMES = ["name", "title"] as const;

// Whether anything asked for since the page opened got no answer from the server.
let unanswered = false;

/** Whether something this page asked for ever went without an answer: what it
 * would have said is not known. */
export const everUnanswered = (): boolean => unanswered;

async function ask(method: string, args: Record<string, string> | FormData, headers: Record<string, string> = {}): Promise<SlackAnswer> {
  let response: Response;
  const session = loadSession();
  // Another is signed in here now, in another tab: nothing more of this page's reader is asked, as it would be asked as the other.
  if (reader && session?.user.id !== reader) return { ok: false, error: "not_authed" };
  const signedIn = session?.token;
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
    unanswered = true;
    return { ok: false, error: "network" };
  }
  if (!response.ok) {
    unanswered = true;
    return { ok: false, error: `http_${response.status}` };
  }
  try {
    const answer = readMessengerAnswer(await response.text()) as SlackAnswer;
    // The call came as no one's: the server doesn't read the sign-in kept
    // here as anyone's, so the person signs in anew and comes back here
    // (signed in again meanwhile, here or in another tab, the page goes on).
    if (!answer.ok && answer.error === "not_authed" && signedIn && loadSession()?.token === signedIn) leaveForSignIn();
    return answer;
  } catch {
    await whenPageStays();
    unanswered = true;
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

/** Where the next page of a paged answer starts, as its response_metadata
 * names it, "" after the last — whether or not the answer says has_more
 * too: the Web API's lists (users.list, conversations.list and the admin lists) never do, and a
 * page left unread shows part of a list as all of it. */
export function nextCursor(answer: SlackAnswer): string {
  const meta = answer.ok ? (answer.response_metadata as { next_cursor?: string } | undefined) : undefined;
  return meta?.next_cursor ?? "";
}

/** nextCursor, by the name some screens know it by. */
export const cursorOf = nextCursor;

/** What went wrong with a call, null when it worked. */
export function failure(answer: SlackAnswer): string | null {
  return answer.ok ? null : answer.error;
}

/** The longest text a message may hold. */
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
