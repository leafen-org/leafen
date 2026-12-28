import type { GraphView } from "@/contentGraph";

// A view's filters and sorts that a viewer changes apply for them alone
// until an editor saves them for everyone; the view's other settings save
// for everyone as they change.

const ADVANCED_KEYS = ["filterGroup", "filters", "filterConjunction"] as const;
const QUERY_KEYS = [...ADVANCED_KEYS, "sorts", "quickFilters"] as const;

/** A view's filters and sorts, or some of them, as its settings hold them. */
export type PersonalQuery = Partial<Record<(typeof QUERY_KEYS)[number], unknown>>;

/**
 * What one viewer changed of a view's filters and sorts, part by part: its
 * sorts, its advanced filter, and the quick filters of each property. A part
 * they left alone isn't here and shows as the view saves it now, so what
 * others save for everyone reaches them whatever of their own they keep, and
 * saving theirs for everyone leaves it. (The whole of a view's filters and
 * sorts, copied at the first change, hid a filter saved since behind one sort
 * of the viewer's own, and saving that sort took the filter away.)
 */
export type OwnQuery = {
  /** Their sorts in place of the view's; none where they took the view's off. */
  sorts?: readonly unknown[];
  /** Their advanced filter in place of the view's; empty where they took it off. */
  advanced?: PersonalQuery;
  /** By property (quickKey), their quick filters in place of the view's on it; none where they took those off. */
  quick?: Readonly<Record<string, readonly unknown[]>>;
  /** The quick filters' order, by property, where they moved one. */
  quickOrder?: readonly string[];
};

type ViewConfig = GraphView["config"];

/** A view's filters and sorts, as its settings hold them. */
export function viewQuery(config: ViewConfig): PersonalQuery {
  const query: PersonalQuery = {};
  for (const key of QUERY_KEYS) {
    if (config[key] !== undefined) query[key] = config[key];
  }
  return query;
}

function withoutQuery(config: ViewConfig): ViewConfig {
  const rest: Record<string, unknown> = { ...config };
  for (const key of QUERY_KEYS) delete rest[key];
  delete rest.search;
  return rest as ViewConfig;
}

/** A view's settings with the given filters and sorts. */
export function withViewQuery(config: ViewConfig, query: PersonalQuery): ViewConfig {
  return { ...withoutQuery(config), ...query } as ViewConfig;
}

/**
 * A view a screen writes from the view it shows, as it is saved: without the
 * toolbar's search, which is the screen's alone and no setting of the view,
 * and, given the view as saved (`saved`), with its own filters and sorts in
 * place of a viewer's. A search spread into a view's other changes was saved
 * with them, and narrowed the view for everyone.
 */
export function viewAsSaved(next: GraphView, saved?: GraphView): GraphView {
  return { ...next, config: withViewQuery(next.config, viewQuery((saved ?? next).config)) };
}

function emptyGroup(value: unknown): boolean {
  if (!value || typeof value !== "object") return true;
  const group = value as { filters?: unknown[]; groups?: unknown[] };
  return !group.filters?.length && (group.groups ?? []).every(emptyGroup);
}

function stable(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(stable).join(",")}]`;
  if (value && typeof value === "object") {
    return `{${Object.keys(value).filter((key) => (value as Record<string, unknown>)[key] !== undefined).sort()
      .map((key) => `${JSON.stringify(key)}:${stable((value as Record<string, unknown>)[key])}`).join(",")}}`;
  }
  return JSON.stringify(value) ?? "null";
}

function queryKey(query: PersonalQuery): string {
  const kept: Record<string, unknown> = {};
  for (const key of QUERY_KEYS) {
    const value = query[key];
    if (value === undefined || value === null || Array.isArray(value) && !value.length) continue;
    if (key === "filterGroup" && emptyGroup(value)) continue;
    kept[key] = value;
  }
  if (kept.filters === undefined && kept.filterGroup === undefined) delete kept.filterConjunction;
  return stable(kept);
}

/** Whether two sets of filters and sorts show the same rows in the same order. */
export function sameViewQuery(left: PersonalQuery, right: PersonalQuery): boolean {
  return queryKey(left) === queryKey(right);
}

const listOf = (value: unknown): readonly unknown[] => Array.isArray(value) ? value : [];

function advancedOf(config: ViewConfig): PersonalQuery {
  return Object.fromEntries(ADVANCED_KEYS.flatMap((key) => config[key] === undefined ? [] : [[key, config[key]]]));
}

/**
 * What a quick filter is told apart by: its property, a dashboard's over
 * several sources (multiSource) apart from the one on its first property
 * alone; a whole group kept as one, by none.
 */
function quickKey(filter: unknown): string {
  const { propertyId, multiSource } = (filter ?? {}) as { propertyId?: unknown; multiSource?: unknown };
  return typeof propertyId === "string" ? `${multiSource ? "sources:" : ""}${propertyId}` : "";
}

function quickByKey(config: ViewConfig): Map<string, unknown[]> {
  const byKey = new Map<string, unknown[]>();
  for (const filter of listOf(config.quickFilters)) {
    const key = quickKey(filter);
    byKey.set(key, [...byKey.get(key) ?? [], filter]);
  }
  return byKey;
}

const quickOrder = (config: ViewConfig) => [...quickByKey(config).keys()];

/** The parts of a view's filters and sorts that differ from `saved` to `shown`, as `shown` has them; null when none do. */
export function ownQuery(saved: ViewConfig, shown: ViewConfig): OwnQuery | null {
  const own: OwnQuery = {};
  if (!sameViewQuery({ sorts: saved.sorts }, { sorts: shown.sorts })) own.sorts = listOf(shown.sorts);
  if (!sameViewQuery(advancedOf(saved), advancedOf(shown))) own.advanced = advancedOf(shown);
  const kept = quickByKey(saved), seen = quickByKey(shown);
  const quick = [...new Set([...kept.keys(), ...seen.keys()])]
    .filter((key) => stable(kept.get(key)) !== stable(seen.get(key))).map((key) => [key, seen.get(key) ?? []]);
  if (quick.length) own.quick = Object.fromEntries(quick);
  if (stable(quickOrder(withOwnQuery(saved, own))) !== stable(quickOrder(shown))) own.quickOrder = quickOrder(shown);
  return Object.keys(own).length ? own : null;
}

function quickWithOwn(config: ViewConfig, own: OwnQuery): unknown[] {
  const mine = new Map(Object.entries(own.quick ?? {}));
  const byKey = quickByKey(config);
  for (const [key, filters] of mine) byKey.set(key, [...filters]);
  const order = own.quickOrder;
  // Those saved since the viewer moved one come after them.
  const place = (key: string) => order?.includes(key) ? order.indexOf(key) : order?.length ?? 0;
  const keys = order ? [...byKey.keys()].sort((left, right) => place(left) - place(right)) : [...byKey.keys()];
  return keys.flatMap((key) => byKey.get(key) ?? []);
}

/** A view's settings as saved with what a viewer changed of its filters and sorts in place of its own. */
export function withOwnQuery(config: ViewConfig, own: OwnQuery): ViewConfig {
  const query = viewQuery(config);
  if (own.sorts) query.sorts = own.sorts;
  if (own.advanced) {
    for (const key of ADVANCED_KEYS) delete query[key];
    Object.assign(query, own.advanced);
  }
  if (own.quick || own.quickOrder) {
    const quick = quickWithOwn(config, own);
    if (quick.length) query.quickFilters = quick;
    else delete query.quickFilters;
  }
  return withViewQuery(config, query);
}

/** What of a viewer's own still differs from the view as saved: a part the view now saves alike is no longer theirs (the same object where all of it is). */
export function ownQueryLeft(saved: ViewConfig, own: OwnQuery): OwnQuery | null {
  const left = ownQuery(saved, withOwnQuery(saved, own));
  return left && stable(left) === stable(own) ? own : left;
}

/** Two of a viewer's own as one, the later's where both changed a part. */
export function ownQueriesJoined(earlier: OwnQuery, later: OwnQuery | undefined): OwnQuery {
  return { ...earlier, ...later, ...(earlier.quick || later?.quick ? { quick: { ...earlier.quick, ...later?.quick } } : {}) };
}

/**
 * A view's settings as they stand now (`now`) with the filters and sorts a
 * save put in them (`before` to `made`) taken back, those saved since left.
 */
export function withQueryTakenBack(now: ViewConfig, before: ViewConfig, made: ViewConfig): ViewConfig {
  const back = ownQuery(made, before);
  if (!back) return now;
  const since = ownQuery(made, now);
  if (since?.sorts) delete back.sorts;
  if (since?.advanced) delete back.advanced;
  if (since?.quickOrder) delete back.quickOrder;
  if (since?.quick && back.quick) back.quick = Object.fromEntries(Object.entries(back.quick).filter(([key]) => !(key in since.quick!)));
  return withOwnQuery(now, back);
}

/**
 * What is a viewer's own in the whole of a view's filters and sorts as this
 * browser kept them before it kept their own changes alone, which doesn't say
 * what of it they had changed: only what the view as saved now has none of —
 * sorts, an advanced filter, a filter on a property. Where the view has
 * another, others may have saved it since, and the view's stays.
 */
export function ownOfWholeQuery(saved: ViewConfig, whole: PersonalQuery): OwnQuery | null {
  const changed = ownQuery(saved, whole as ViewConfig);
  if (!changed) return null;
  const none = {} as ViewConfig, kept = quickByKey(saved);
  const own: OwnQuery = {};
  if (changed.sorts?.length && !listOf(saved.sorts).length) own.sorts = changed.sorts;
  if (changed.advanced && sameViewQuery(advancedOf(saved), none) && !sameViewQuery(changed.advanced, none)) own.advanced = changed.advanced;
  const quick = Object.entries(changed.quick ?? {}).filter(([key, filters]) => filters.length && !kept.has(key));
  if (quick.length) own.quick = Object.fromEntries(quick);
  return Object.keys(own).length ? own : null;
}

/**
 * Splits a change to a view a viewer sees with their own filters and sorts:
 * what of the filters and sorts is now theirs (null when they match the
 * view's again, undefined when unchanged), and the view to save for everyone
 * when its other settings changed, keeping the view's own filters and sorts.
 */
export function splitViewChange(saved: GraphView, seen: GraphView, next: GraphView): {
  own: OwnQuery | null | undefined;
  save: GraphView | null;
} {
  const own = sameViewQuery(viewQuery(next.config), viewQuery(seen.config)) ? undefined : ownQuery(saved.config, next.config);
  const rest = (view: GraphView) => stable({ ...view, config: withoutQuery(view.config) });
  return { own, save: rest(next) === rest(seen) ? null : viewAsSaved(next, saved) };
}

/**
 * Whether a change to a view's settings changes its filters and sorts alone,
 * which stay the viewer's own: a database whose structure isn't theirs (its
 * lock, a share to edit its content alone) still takes those.
 */
export function changesQueryAlone(before: ViewConfig, after: ViewConfig): boolean {
  return stable(withoutQuery(before)) === stable(withoutQuery(after));
}
