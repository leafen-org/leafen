import { LeafenApiError } from "@/apiErrors";
import { pagesAddressesRead } from "./pagesAddressSpace.mjs";
import { onServerAnswersAgain } from "./serverAnswers";
import { serverOrigin } from "./serverOrigin";

// The app's window draws its server's data with the screens it carries, and
// the app updates itself ahead of the servers it signs in to: for weeks a new
// app meets servers of an earlier release. A read this release asks in a new
// form — a query name, an address of its own — is refused there, though the
// earlier form of the same read still answers; so is a save that carries more
// than the server takes for it. The rule for every such request is here: ask
// in this release's form, and where the server refuses the form itself, in
// the earlier one. A page in a browser is its server's own, and its requests
// are never refused so.

/** The code a server answers an API address with that none of its routes has. */
const NO_SUCH_API = "LEAFEN_API_ROUTE_NOT_FOUND";

/** Whether a failure says the server has no such API: a part of the screen that asks it has nothing to show there. */
export function serverLacksApi(error: unknown): boolean {
  return error instanceof LeafenApiError && error.code === NO_SUCH_API;
}

/**
 * Whether a refusal is of the request's form, not of what it asked about: the
 * server has no such API, holds the request to less than it carries, or
 * refuses the query's names or values (the fields its error names, a query's
 * with a "?" before them).
 */
function refusedForItsForm(error: unknown): boolean {
  return serverLacksApi(error)
    || (error instanceof LeafenApiError && error.status === 413)
    || (error instanceof LeafenApiError && error.status === 400 && (error.fields ?? []).some((name) => name.startsWith("?")));
}

/**
 * Whether a change was refused for a field the server doesn't read, one of
 * those its error names: a server of an earlier release keeps nothing by it,
 * and the change is made another way there, or on this device alone.
 */
export function serverReadsNoField(error: unknown, field: string): boolean {
  return error instanceof LeafenApiError && error.status === 400 && (error.fields ?? []).includes(field);
}

/**
 * Whether the server the app's window is signed in to is known to be of a
 * release before the app platform: its settings don't say it reads the pages'
 * address space, which came with it. The ways onto the platform, and to what
 * came beside it, aren't offered there.
 */
export function serverBeforePlatform(): boolean {
  return !pagesAddressesRead();
}

// The requests each server took only in the earlier form, so the next one asks
// in it at once. A server that went away and answers again may have been
// updated meanwhile, and is asked in this release's form again.
const askedEarlier = new Set<string>();
let hearing = false;

function rememberEarlier(key: string) {
  askedEarlier.add(key);
  if (hearing) return;
  hearing = true;
  onServerAnswersAgain(() => askedEarlier.clear());
}

/**
 * A read's answer, or a save's, asked in this release's form (`now`), or in
 * the form servers of an earlier release read (`earlier`, which answers in
 * this release's shape) where the server refuses the new one for its form.
 * Any other failure is the request's own. `read` names the request, the same
 * for each time it is made.
 */
export async function askAsServerReads<T>(read: string, now: () => Promise<T>, earlier: () => Promise<T>): Promise<T> {
  const key = `${serverOrigin()}\n${read}`;
  if (askedEarlier.has(key)) return earlier();
  try {
    return await now();
  } catch (error) {
    if (!refusedForItsForm(error)) throw error;
    const answer = await earlier();
    rememberEarlier(key);
    return answer;
  }
}
