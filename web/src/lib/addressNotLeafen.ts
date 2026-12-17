import { useSyncExternalStore } from "react";

/**
 * The code a request fails with when its answer came from something other
 * than Leafen at this address (answerIsNotLeafen): the app makes it, the
 * server never sends it.
 */
export const ADDRESS_NOT_LEAFEN_CODE = "LEAFEN_ADDRESS_NOT_LEAFEN";

/**
 * Whether a failed answer is another's than Leafen's at this address.
 * Leafen's own failed answers are JSON naming their code; a page of HTML or
 * text in their place — the front of a temporary tunnel address that has
 * gone (Cloudflare's 530 for a quick tunnel whose address changed as Leafen
 * started again), another site at the name — means the address doesn't
 * reach Leafen now. They read as the page missing and as the service
 * failing, wait a moment, before. A proxy's 502, 503 or 504 says instead
 * that the server behind it is away (apiTransport.ts statusSaysServerAway),
 * and an empty answer says nothing either way.
 */
export function answerIsNotLeafen(status: number, text: string): boolean {
  if ((status >= 200 && status < 300) || status === 0 || status === 502 || status === 503 || status === 504) return false;
  if (text.trim() === "") return false;
  try {
    JSON.parse(text);
    return false;
  } catch {
    return true;
  }
}

/**
 * The status to read from an answer that isn't Leafen's. Its own says nothing
 * of what was asked: a network's "403, blocked" to every write read as Leafen
 * refusing the change, which was then undone on the screen and dropped from
 * the device. It reads as a gateway's that didn't reach the server (502) —
 * but for one that says the request is too large for the way there, which no
 * wait makes smaller.
 */
export function statusOfAnothersAnswer(status: number): number {
  return status >= 502 || tooLargeForTheWay(status) ? status : 502;
}

/** Whether a status says the request itself is too large for something on its way. */
export function tooLargeForTheWay(status: number): boolean {
  return status === 413 || status === 414 || status === 431;
}

// What a network answers for a way it doesn't let a request go: a company's
// proxy, a guest network that lets a page load and nothing be sent.
const WAY_REFUSED = new Set([403, 405, 407, 451]);

/**
 * Whether a failed answer refuses the way to the server rather than speaks
 * for it: Leafen's own refusals always name their code (`named`). One with
 * a page or words in it is told by those (answerIsNotLeafen); this is the
 * empty one, or another's JSON.
 */
export function answerRefusesTheWay(status: number, named: boolean): boolean {
  return !named && WAY_REFUSED.has(status);
}

/** Whether an answer that says it went well is a web page, which Leafen's API never answers with: a network's own sign-in or notice page in its place. */
export function pageInPlaceOfAnswer(answer: Pick<Response, "headers" | "ok">): boolean {
  return answer.ok && /^text\/html\b/iu.test(answer.headers.get("content-type") ?? "");
}

/**
 * Whether something else answered in Leafen's place, by the rules above, for a request that reads its answer itself
 * (an app's calls, components/apps/appAskServer.ts); the product's own go by them in apiTransport.ts. `sends`: one that
 * reads may be answered with a web page that is what it asked for, a file's bytes.
 */
export async function answeredByAnother(answer: Response, sends: boolean): Promise<boolean> {
  if (answer.ok) return sends && pageInPlaceOfAnswer(answer);
  if (tooLargeForTheWay(answer.status)) return false;
  const text = await answer.clone().text().catch(() => "");
  if (answerIsNotLeafen(answer.status, text)) return true;
  let code: unknown;
  try {
    code = (JSON.parse(text) as { error?: { code?: unknown } } | null)?.error?.code;
  } catch {
    // An empty answer names nothing.
  }
  return answerRefusesTheWay(answer.status, typeof code === "string");
}

let notLeafen = false;
const listeners = new Set<() => void>();

function told(next: boolean) {
  if (notLeafen === next) return;
  notLeafen = next;
  for (const listener of [...listeners]) listener();
}

/** Notes an answer that wasn't Leafen's at this address, until Leafen answers again. */
export function noteAddressNotLeafen() {
  told(true);
}

/** Leafen answered at this address. */
export function noteLeafenAnswered() {
  told(false);
}

/** Whether this address last answered with something other than Leafen. */
export function addressNotLeafen(): boolean {
  return notLeafen;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** Follows whether this address answers with something other than Leafen (addressNotLeafen). */
export function useAddressNotLeafen(): boolean {
  return useSyncExternalStore(subscribe, addressNotLeafen, () => false);
}
