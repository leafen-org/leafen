// The workspace's people read to the last, in the order the places they are
// picked from show them.
import { callMethod } from "./api";
import { readEvery } from "./every";

type Listed = { id: string; real_name?: string; is_bot?: boolean; is_external?: boolean };

// Its own people first, then the bots, then those of other organizations.
const rank = (one: Listed) => (one.is_external ? 2 : one.is_bot ? 1 : 0);

/** Everyone users.list answers — it answers them as they came to be known —,
 * by name; or why they couldn't be read. Those of other organizations, met
 * in shared channels, too: users.list leaves them out unless asked. */
export async function readPeople<T extends Listed>(): Promise<{ ok: true; items: T[] } | { ok: false; error: string }> {
  const read = await readEvery<T>("users.list", "members", { include_external: "true" });
  if (!read.ok) return read;
  const named = read.items.map((one) => ({ one, at: rank(one), name: (one.real_name || one.id).toLowerCase() }));
  named.sort((a, b) => a.at - b.at || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  return { ok: true, items: named.map(({ one }) => one) };
}

// How many people one call asks about by their IDs: the server's most.
const MOST_ASKED = 100;
// How long a person read stays the answer for whoever asks of them next.
const LATELY = 30_000;

// What one read said of a person: them, not there for the reader, or not read.
type Said = { user: { id: string } } | "missing" | "failed";

// Those being asked about and those read lately, shared by every place that
// meets someone it doesn't know — the people (usePeople) and the names of a
// conversation (useChannelRefresh) meet the same stranger as they write —:
// one met by two at once is asked once.
const asking = new Map<string, Promise<Said>>();
const lately = new Map<string, { at: number; said: Said }>();

/** People by their IDs, a hundred to a call (users.infos), never one call
 * each, and never one asked about already or read just now: those read,
 * those not there for the reader (Slackbot, someone gone, one a guest
 * doesn't see) — no one to ask again —, and those a read that failed left
 * out, to ask again. */
export async function readPeopleByID<T extends { id: string }>(ids: string[]): Promise<{ read: T[]; missing: string[]; failed: string[] }> {
  const now = Date.now();
  for (const [id, one] of lately) if (one.at <= now - LATELY) lately.delete(id);
  const unasked = [...new Set(ids)].filter((id) => !asking.has(id) && !lately.has(id));
  for (let from = 0; from < unasked.length; from += MOST_ASKED) {
    const some = unasked.slice(from, from + MOST_ASKED);
    const call = callMethod("users.infos", { users: some.join(",") }).then((answer) => {
      const said = new Map<string, Said>(some.map((id) => [id, answer.ok ? "missing" : "failed"]));
      if (answer.ok) for (const user of answer.users as { id: string }[]) said.set(user.id, { user });
      for (const id of some) {
        asking.delete(id);
        // One that couldn't be read is asked anew by the next who meets them.
        if (said.get(id) !== "failed") lately.set(id, { at: Date.now(), said: said.get(id)! });
      }
      return said;
    });
    for (const id of some) asking.set(id, call.then((said) => said.get(id)!));
  }
  const read: T[] = [], missing: string[] = [], failed: string[] = [];
  for (const id of new Set(ids)) {
    const said = (await (asking.get(id) ?? lately.get(id)?.said)) ?? "failed";
    if (said === "missing") missing.push(id);
    else if (said === "failed") failed.push(id);
    else read.push(said.user as T);
  }
  return { read, missing, failed };
}
