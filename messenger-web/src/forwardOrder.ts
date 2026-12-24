// The order a forward's places are offered in: those the reader opened last,
// the conversation it is forwarded from not counted among them, then the rest
// by their newest message; and of those a few letters find, the ones whose
// name begins with them first, a person or a channel before a group of people.
import type { ForwardTarget } from "./Forward";
import { sought } from "./nameMatch";
import { calledBy } from "./peopleNames";
import { readRecent } from "./QuickSearch";

export type Offer = ForwardTarget & { conversation?: string; latest?: number };

/** Every place, in the order it is offered. */
export function forwardOrder(all: Offer[], from?: string): Offer[] {
  const opened = readRecent().flatMap((one) => (one.kind === "conversation" && one.id !== from ? [one.id] : []));
  const at = (one: Offer) => {
    const found = opened.indexOf(one.conversation ?? "");
    return found < 0 ? opened.length : found;
  };
  return all.map((one, index) => ({ one, index })).sort((a, b) => at(a.one) - at(b.one) || (b.one.latest ?? 0) - (a.one.latest ?? 0) || a.index - b.index).map(({ one }) => one);
}

/** Those what is typed finds (sought), the likeliest first: a person by any name of theirs. */
export function forwardFound(all: Offer[], nameOf: (one: Offer) => string, typed: string): Offer[] {
  const { wanted, sign } = sought(typed);
  const asked = sign ? all.filter((one) => (one.kind === "dm") === (sign === "@")) : all;
  if (!wanted) return asked;
  const rank = (one: Offer) => (nameOf(one).toLowerCase().startsWith(wanted) ? 0 : 2) + (one.kind === "group" ? 1 : 0);
  return asked.filter((one) => nameOf(one).toLowerCase().includes(wanted) || (one.kind === "dm" && calledBy(one.person, wanted))).sort((a, b) => rank(a) - rank(b));
}
