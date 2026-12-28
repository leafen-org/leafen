import type { GraphView } from "@/contentGraph";
import { deviceValue, parseStored, personValue, storeDeviceValue, storePersonValue } from "@/lib/browserStorage";
import { ownOfWholeQuery, viewQuery, type OwnQuery } from "./databasePersonalQuery";

// What a viewer changed of a view's filters and sorts for themselves: in
// this browser, for that person and view, so a reload keeps it while others
// see the view as saved; resetting it forgets it here. The most recently
// changed views are kept.

const KEY = "leafen:v2:database-personal-queries";
const LIMIT = 200;

type Queries = Record<string, unknown>;

function asQueries(value: unknown): Queries {
  return value && typeof value === "object" && !Array.isArray(value) ? value as Queries : {};
}

// Each person's views are kept apart. Before, every person's were in one
// record under "person:view"; a person's first read takes their own out.
function readAll(userId: string | undefined): Queries {
  if (!userId) return {};
  const own = personValue(KEY, { userId });
  if (own !== null) return asQueries(parseStored(own));
  const shared = asQueries(parseStored(deviceValue(KEY)));
  const prefix = `${userId}:`;
  const mine: Queries = {};
  for (const [key, value] of Object.entries(shared)) {
    if (!key.startsWith(prefix)) continue;
    mine[key.slice(prefix.length)] = value;
    delete shared[key];
  }
  if (Object.keys(mine).length) {
    storePersonValue(KEY, JSON.stringify(mine), { userId });
    storeDeviceValue(KEY, Object.keys(shared).length ? JSON.stringify(shared) : null);
  }
  return mine;
}

const isRecord = (value: unknown): value is Record<string, unknown> => Boolean(value) && typeof value === "object" && !Array.isArray(value);

function asOwnQuery(value: Record<string, unknown>): OwnQuery | null {
  const own: OwnQuery = {};
  if (Array.isArray(value.sorts)) own.sorts = value.sorts;
  if (isRecord(value.advanced)) own.advanced = value.advanced;
  if (isRecord(value.quick)) own.quick = Object.fromEntries(Object.entries(value.quick).filter((entry): entry is [string, unknown[]] => Array.isArray(entry[1])));
  if (Array.isArray(value.quickOrder)) own.quickOrder = value.quickOrder.filter((key): key is string => typeof key === "string");
  return Object.keys(own).length ? own : null;
}

/**
 * What this person changed here of a view's filters and sorts, if anything.
 * One kept before as the whole of them is read against the view as saved now
 * (ownOfWholeQuery), and kept as their own changes from then on.
 */
export function readOwnQuery(userId: string | undefined, view: GraphView): OwnQuery | undefined {
  const stored = readAll(userId)[view.id];
  if (!isRecord(stored)) return undefined;
  if (isRecord(stored.own)) return asOwnQuery(stored.own) ?? undefined;
  const own = ownOfWholeQuery(view.config, viewQuery(stored as GraphView["config"]));
  writeOwnQuery(userId, view.id, own);
  return own ?? undefined;
}

/** What this person changed here of every view's filters and sorts, by view, the latest changed last. */
export function ownQueriesKept(userId: string | undefined): Record<string, OwnQuery> {
  return Object.fromEntries(Object.entries(readAll(userId)).flatMap(([viewId, stored]) => {
    const own = isRecord(stored) && isRecord(stored.own) ? asOwnQuery(stored.own) : null;
    return own ? [[viewId, own]] : [];
  }));
}

/** Keeps, or with null forgets, what this person changed of a view's filters and sorts here. */
export function writeOwnQuery(userId: string | undefined, viewId: string, own: OwnQuery | null) {
  if (!userId) return;
  const all = readAll(userId);
  if (!own && !(viewId in all)) return;
  delete all[viewId];
  if (own) all[viewId] = { own };
  const keys = Object.keys(all);
  for (const old of keys.slice(0, Math.max(0, keys.length - LIMIT))) delete all[old];
  // Without storage the filters and sorts still apply for this visit.
  storePersonValue(KEY, JSON.stringify(all), { userId });
}
