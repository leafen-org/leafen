// A paged list read to its end, for what looks through all of it: a page is
// part of a list, and one taken for all of it misses what comes after.
import { callMethod, list, nextCursor } from "./api";

/** How many a page is asked for: the most the server gives at once. */
export const PAGE = "1000";

/** Every item of a method's list, or why a page of it couldn't be read —
 * never some of it as all. */
export async function readEvery<T>(method: string, field: string, args: Record<string, string> = {}): Promise<{ ok: true; items: T[] } | { ok: false; error: string }> {
  const items: T[] = [];
  for (let cursor = ""; ; ) {
    const answer = await callMethod(method, { limit: PAGE, ...args, ...(cursor ? { cursor } : {}) });
    const page = list<T>(answer, field);
    if (!page) return { ok: false, error: answer.ok ? "network" : answer.error };
    items.push(...page);
    if (!(cursor = nextCursor(answer))) return { ok: true, items };
  }
}
