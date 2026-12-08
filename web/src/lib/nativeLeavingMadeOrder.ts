/*
 * Changes written down past the leaving list (nativeLeavingOverflow.ts) that
 * no list names any more are named again in the order they were made
 * (nativeLeavingUnnamed.ts): taken into the store in the order of their keys,
 * random ids, the parts of a paste went to the server out of order, each
 * refused for naming lines a part not yet sent makes, and the store waited
 * behind the first refused (2026-12-08: the browser killed as 30,000 pasted
 * lines showed, its list of them gone with it and their parts left past it,
 * the page opened again stood at 1,000 of the lines, the page showing 30,000
 * empty ones). A change written down as it is made carries when (`made`,
 * nativeLeavingAtOnce.ts); one without it — written as its page went, or by
 * a build before — comes after those it names what they make, so none goes
 * ahead of what it needs.
 */

/** Rises with every change this tab writes down, from the clock: two made in one millisecond keep their order. */
let lastMade = 0;
export function madeNow(): number {
  lastMade = Math.max(Date.now(), lastMade + 1);
  return lastMade;
}

type Kept = { record: unknown };

// What a change makes (the ids its upserts give their items) and every id it names otherwise.
function idsOf(record: unknown): { makes: Set<string>; names: Set<string> } {
  const makes = new Set<string>();
  const names = new Set<string>();
  const listed = (record as { input?: { operations?: unknown } } | null)?.input?.operations;
  const operations: unknown[] = Array.isArray(listed) ? listed : [];
  const visit = (value: unknown) => {
    if (typeof value === "string") names.add(value);
    else if (Array.isArray(value)) for (const item of value) visit(item);
    else if (value && typeof value === "object") for (const item of Object.values(value)) visit(item);
  };
  for (const operation of operations) {
    if (!operation || typeof operation !== "object") continue;
    const { kind, ...parts } = operation as { kind?: unknown } & Record<string, unknown>;
    if (typeof kind === "string" && kind.startsWith("upsert")) {
      for (const part of Object.values(parts)) {
        const id = (part as { id?: unknown } | null)?.id;
        if (typeof id === "string") makes.add(id);
      }
    }
    visit(parts);
  }
  for (const id of makes) names.delete(id);
  return { makes, names };
}

/**
 * The changes in the order they were made: by `made` where they carry it, as
 * they came otherwise, each after any change that makes what it names.
 */
export function inMadeOrder<T extends Kept>(kept: readonly T[]): T[] {
  const made = (item: T) => {
    const at = (item.record as { made?: unknown } | null)?.made;
    return typeof at === "number" && Number.isFinite(at) ? at : Number.POSITIVE_INFINITY;
  };
  const all = kept.map((item, at) => ({ item, at, ...idsOf(item.record), needs: new Set<number>() }));
  const maker = new Map<string, number>();
  all.forEach((one, at) => { for (const id of one.makes) maker.set(id, at); });
  all.forEach((one, at) => {
    for (const id of one.names) {
      const other = maker.get(id);
      if (other !== undefined && other !== at) one.needs.add(other);
    }
  });
  const waiting = [...all].sort((a, b) => made(a.item) - made(b.item) || a.at - b.at);
  const placed = new Set<number>();
  const ordered: T[] = [];
  while (waiting.length) {
    // The first whose makers are all placed; the first of all when they name each other.
    const ready = waiting.findIndex((one) => [...one.needs].every((other) => placed.has(other)));
    const [next] = waiting.splice(Math.max(0, ready), 1);
    placed.add(next.at);
    ordered.push(next.item);
  }
  return ordered;
}
