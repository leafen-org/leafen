import type { GraphView } from "@/contentGraph";

/**
 * "내 작업"'s views are kept whole, every view in one list, and what one
 * place changed goes over the list another has since kept: what is changed
 * here (`mine`, made over `base`) is laid on the views as they are now
 * (`theirs`) — a view made, taken away or changed here alone, setting by
 * setting — so neither takes away what the other did (2026-12-13: a filter
 * changed in a tab opened before took away the view another tab had made).
 */

type Views = readonly GraphView[];
type Fields = Readonly<Record<string, unknown>>;

// What the page keeps for itself — its lock, star and cover — lies in the settings of its first view, whichever that is
// (withPageKept; the server's my_task_page_settings.go).
const PAGE_KEYS = ["viewsLocked", "myTasksFavorite", "myTasksCover", "myTasksCoverPosition"];
// A view's order is one thing, kept one way or the other (myTasksViewOrder.ts).
const ORDER_KEYS = ["rowOrder", "rowPlaces"];

const same = (left: unknown, right: unknown) => JSON.stringify(left) === JSON.stringify(right);
export const sameMyTaskViews = (left: Views, right: Views) => left === right || same(left, right);

const firstOf = (views: Views): Fields => views[0]?.config ?? {};
const keepsPage = ({ config }: GraphView) => PAGE_KEYS.some((key) => key in config);

/** The view keeping `page` for the page, in place of what it kept for it. */
function keeping(view: GraphView, page: Fields): GraphView {
  const own = Object.entries(view.config).filter(([key]) => !PAGE_KEYS.includes(key));
  return { ...view, config: Object.fromEntries([...own, ...Object.entries(page).filter(([key]) => PAGE_KEYS.includes(key))]) as GraphView["config"] };
}

/**
 * The views as changed (`next`), what `was`'s first view keeps for the page
 * going on to the one that is first now, where that is another — the first
 * was taken away, or moved — and kept by no view beside it, such as one made
 * from the first (2026-12-13: the first view taken away took the page's star,
 * its line among the sidebar's favorites, its cover and its lock with it).
 */
export function withPageKept(was: Views, next: Views): Views {
  if (!next.length || !was.length) return next;
  const moved = next[0].id !== was[0].id;
  if (!moved && !next.some((view, index) => index > 0 && keepsPage(view))) return next;
  return next.map((view, index) => index ? keepsPage(view) ? keeping(view, {}) : view : moved ? keeping(view, firstOf(was)) : view);
}

/**
 * The views with those of `changed` in their places. Their tabs moved, the
 * list goes in their new order: it is the order they show in, its first the
 * one Home shows (2026-12-13: a tab moved took its new place on the server
 * alone, and stood where it was on the screen).
 */
export function withViewsChanged(views: Views, changed: Views): Views {
  const next = new Map(changed.map((view) => [view.id, view]));
  const after = views.map((view) => next.get(view.id) ?? view);
  if (after.every(({ position }, index) => position === views[index].position)) return after;
  return [...after].sort((left, right) => left.position < right.position ? -1 : left.position > right.position ? 1 : 0);
}

/**
 * The views as they go to the server over those it keeps (`base`): where
 * another view is first than there, what the page keeps none of is said too
 * (null), as the server carries over what a list leaves unsaid.
 */
export function withPageSaid(base: Views, views: Views): Views {
  if (!views.length || views[0].id === base[0]?.id) return views;
  const [first, ...rest] = views;
  return [keeping(first, Object.fromEntries(PAGE_KEYS.map((key) => [key, first.config[key] ?? null]))), ...rest];
}

/**
 * `theirs` with the fields `mine` changed against `base`. Over a list never
 * read (`unread`, `base` the view a new person has), one kept there as other
 * than `base` stays as it is kept: it was never seen here.
 */
function laidOver(base: Fields, mine: Fields, theirs: Fields, keys: Iterable<string>, unread: boolean): Fields {
  const next: Record<string, unknown> = { ...theirs };
  const pick = (fields: Fields, key: string) => ORDER_KEYS.includes(key) ? ORDER_KEYS.map((part) => fields[part]) : fields[key];
  for (const key of keys) {
    if (same(pick(mine, key), pick(base, key)) || (unread && !same(pick(theirs, key), pick(base, key)))) continue;
    if (mine[key] === undefined) delete next[key];
    else next[key] = mine[key];
  }
  return next;
}

const keysOf = (...fields: Fields[]) => new Set(fields.flatMap((each) => Object.keys(each)));

/** What is changed here laid on the views kept now; `unread`: those were never read here, the change made over the view a new person has. */
export function mergeMyTaskViews(base: Views, mine: Views, theirs: Views, unread = false): Views {
  const was = new Map(base.map((view) => [view.id, view])), now = new Map(mine.map((view) => [view.id, view]));
  const there = new Set(theirs.map(({ id }) => id));
  const merged = theirs.filter(({ id }) => unread || !was.has(id) || now.has(id)).map((view): GraphView => {
    const [before, after] = [was.get(view.id), now.get(view.id)];
    if (!before || !after) return view;
    const { config: beforeConfig, ...beforeView } = before, { config: afterConfig, ...afterView } = after, { config, ...rest } = view;
    const settings = keysOf(beforeConfig, afterConfig);
    for (const key of PAGE_KEYS) settings.delete(key);
    return { ...laidOver(beforeView, afterView, rest, keysOf(beforeView, afterView), unread),
      config: laidOver(beforeConfig, afterConfig, config, settings, unread) } as unknown as GraphView;
  });
  merged.push(...mine.filter(({ id }) => !was.has(id) && !there.has(id)));
  // Their tabs moved here, they go in that order, those made elsewhere after them.
  const both = (views: Views) => views.filter(({ id }) => was.has(id) && now.has(id)).map(({ id }) => id);
  if (!same(both(base), both(mine))) {
    const place = new Map(mine.map(({ id }, index) => [id, index]));
    merged.sort((left, right) => (place.get(left.id) ?? mine.length) - (place.get(right.id) ?? mine.length));
  }
  const [first] = merged;
  // Every view taken away, one here and the rest there: those here stay.
  if (!first) return mine;
  // The page's go on from the view that keeps them there.
  const kept = first.id === theirs[0]?.id ? first : keeping(first, firstOf(theirs));
  merged[0] = { ...kept, config: laidOver(firstOf(base), firstOf(mine), kept.config, PAGE_KEYS, unread) as GraphView["config"] };
  return merged;
}
