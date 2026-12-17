import { readDatabaseRowTrashAlong } from "@/databaseRowPageApi";
import type { Session } from "@/types";

type Row = { id: string; holdsSubitems?: boolean };

/** How long a press waits for a count not in yet before its question asks without one. */
const COUNT_WAIT_MS = 1000;
/** How long a count read ahead stands for its row before a press reads it again, and before another reading ahead does. */
const AHEAD_KEPT_MS = 60_000;
const AHEAD_FRESH_MS = 5_000;

/**
 * How many sub-items go to the trash with rows known by their pages alone, or
 * listed apart from their sub-items ("내 작업"): their reads say only that
 * they hold some, as counting them walks all that is under each, and the
 * server counts them as a row's menu opens, or as a row is chosen
 * (`readAhead`), so the press that asks has the number; a row not read ahead
 * is counted at the press (`along`, `of`). Null where the server doesn't give
 * each by then: out of reach, or still counting.
 */
export function createRowTrashAlong(session: Session) {
  const ahead = new Map<string, { at: number; along: Promise<number | null> }>();
  const read = (row: Row) => readDatabaseRowTrashAlong(session, row.id).then(({ subitems }) => subitems, () => null);
  const kept = (row: Row) => {
    const known = ahead.get(row.id);
    return known && performance.now() - known.at < AHEAD_KEPT_MS ? known.along : read(row);
  };
  const along = (rows: readonly (Row | null | undefined)[]): Promise<number | null> => {
    const holding = rows.filter((row): row is Row => Boolean(row?.holdsSubitems));
    if (!holding.length) return Promise.resolve(0);
    const counted = Promise.all(holding.map(kept))
      .then((counts) => counts.reduce<number | null>((sum, count) => sum === null || count === null ? null : sum + count, 0));
    return Promise.race([
      counted,
      new Promise<null>((resolve) => { window.setTimeout(resolve, COUNT_WAIT_MS, null); }),
    ]);
  };
  return {
    readAhead(row: Row | null | undefined) {
      if (!row?.holdsSubitems) return;
      const fresh = ahead.get(row.id);
      if (fresh && performance.now() - fresh.at < AHEAD_FRESH_MS) return;
      for (const [id, known] of ahead) if (performance.now() - known.at >= AHEAD_KEPT_MS) ahead.delete(id);
      ahead.set(row.id, { at: performance.now(), along: read(row) });
    },
    of: (row: Row | null | undefined) => along([row]),
    along,
  };
}
