// What a service says of a part of it still being tried out: the messenger's
// calls, in one line where a call is begun (callsTried). The words are this
// folder's own (locales/<language>/earlyAccess.json), English the source every
// other language follows; a language without its bundle reads English.
//
// A service's own first-time window, as the office's introduction, is put
// away for good (firstTimeWindowClosed, closeFirstTimeWindow): read from the
// account first (internal/app/account_early_access.go, through the account's
// display preferences), kept in this browser too, and sent again where the
// account didn't take it.
import { loadSession } from "./authSessionStore";
import { fetchSignedIn } from "./signedInRequests";
import { languageRead, wordsFrom } from "./sharedWords";
import "./earlyAccess.css";
import en from "./locales/en/earlyAccess.json";

/** The services' own first-time windows the account keeps. */
export type FirstTimeWindow = "officeIntro";

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/earlyAccess.json", { eager: true }), en);

/** That calls are still being tried out, in one line, where one is begun. */
export function callsTried(language?: string): string {
  return wordsIn(languageRead(language))("calls");
}

const PREFERENCES = "/api/leafen/v1/account/display-preferences";
// What the person closed in this browser, by account: a first-time window they
// put away, with the moment they did. A list of names alone is what this
// browser kept before a closing had its moment, read as closed at no moment.
const CLOSED_KEY = "leafen:early-access-closed";

function closedKey(userId: string): string {
  return `${CLOSED_KEY}:${encodeURIComponent(userId)}`;
}

function closedHere(userId: string): Record<string, number> {
  try {
    const kept = JSON.parse(localStorage.getItem(closedKey(userId)) ?? "{}") as unknown;
    if (Array.isArray(kept)) return Object.fromEntries(kept.filter((name): name is string => typeof name === "string").map((name) => [name, 0]));
    if (!kept || typeof kept !== "object") return {};
    return Object.fromEntries(Object.entries(kept).filter((one): one is [string, number] => typeof one[1] === "number"));
  } catch {
    return {};
  }
}

/** Keeps here that the person closed it, at a moment: the later of it and one kept before. */
function keepClosedHere(userId: string, name: FirstTimeWindow, at: number): void {
  const closed = closedHere(userId);
  if ((closed[name] ?? -1) >= at) return;
  try {
    localStorage.setItem(closedKey(userId), JSON.stringify({ ...closed, [name]: at }));
  } catch {
    // A browser that keeps nothing goes by the account alone.
  }
}

/** The names an answer of the display preferences says stay closed now, or null where it doesn't say. */
function closedIn(answer: unknown): string[] | null {
  const { earlyAccessCardsClosed } = (answer ?? {}) as { earlyAccessCardsClosed?: unknown };
  return Array.isArray(earlyAccessCardsClosed) ? earlyAccessCardsClosed.filter((name): name is string => typeof name === "string") : null;
}

/** What the account says stays closed, or null where the server didn't say or `signal` stopped the asking. */
async function closedOnAccount(signal: AbortSignal): Promise<string[] | null> {
  const response = await fetchSignedIn(PREFERENCES).catch(() => null);
  const closed = response?.ok ? closedIn(await response.json().catch(() => null)) : null;
  return signal.aborted ? null : closed;
}

/** Has the account keep that the person put a window away. */
async function closeOnAccount(name: FirstTimeWindow): Promise<void> {
  await fetchSignedIn(PREFERENCES, {
    method: "PATCH",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ earlyAccessCardClosed: name }),
  }).catch(() => null);
}

/**
 * Whether the person put a first-time window away, on any of their devices:
 * read from the account first, so one put away elsewhere doesn't show for a
 * moment. One this account put away in this browser whose putting away it
 * didn't take is sent again. Where the account can't be read, this browser
 * answers.
 */
export async function firstTimeWindowClosed(name: FirstTimeWindow, signal?: AbortSignal): Promise<boolean> {
  const userId = loadSession()?.user.id;
  if (!userId) return false;
  const here = name in closedHere(userId);
  const closed = await closedOnAccount(signal ?? new AbortController().signal);
  if (closed === null) return here;
  if (closed.includes(name)) return (keepClosedHere(userId, name, 0), true);
  if (here) return (keepClosedHere(userId, name, 0), void closeOnAccount(name), true);
  return false;
}

/** The person put a first-time window away: kept here and on the account. */
export function closeFirstTimeWindow(name: FirstTimeWindow): void {
  const userId = loadSession()?.user.id;
  if (!userId) return;
  keepClosedHere(userId, name, Date.now());
  void closeOnAccount(name);
}
