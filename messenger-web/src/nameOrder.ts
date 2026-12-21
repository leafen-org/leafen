// Names in a language's own order, by one comparer kept for each language:
// making one for every two names is most of what sorting thousands costs.
const orders = new Map<string, (a: string, b: string) => number>();

export function nameOrder(language: string): (a: string, b: string) => number {
  let order = orders.get(language);
  if (!order) orders.set(language, (order = new Intl.Collator(language).compare));
  return order;
}

const sorted = new WeakMap<object, { language: string; entries: [string, string][] }>();

/** Everyone's IDs and names in the order of their names, put in order once
 * for as long as the names are the same ones. */
export function inNameOrder(names: Record<string, string>, language: string): [string, string][] {
  const known = sorted.get(names);
  if (known?.language === language) return known.entries;
  const order = nameOrder(language);
  const entries = Object.entries(names).sort((a, b) => order(a[1], b[1]));
  sorted.set(names, { language, entries });
  return entries;
}

/** Channels in the order of their names, as the places one is picked from
 * show them: the server answers them as they were made. */
export function channelsByName<T extends { name?: string }>(channels: T[]): T[] {
  return [...channels].sort((a, b) => ((a.name ?? "") < (b.name ?? "") ? -1 : (a.name ?? "") > (b.name ?? "") ? 1 : 0));
}
