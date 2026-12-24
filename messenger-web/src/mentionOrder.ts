// The order "@" lists those it may call on: the ones in the channel the reader
// was last with first, then the rest of it, then those outside it, the last
// they were with before the others. @here and @channel stand among the first
// few, where the eye is, never before the people most likely meant; a call
// typed whole comes first.
import type { Person } from "./Frame";
import { keep, keptJSON } from "./kept";
import type { Suggestion } from "./SuggestList";

const CALLED = "mentioned";
// How many people a browser remembers having been called on.
const MOST = 100;

/** Notes that the reader called on someone just now. */
export function noteCalled(id: string) {
  const all = { ...keptJSON<Record<string, number>>(CALLED, {}), [id]: Math.floor(Date.now() / 1000) };
  keep(CALLED, JSON.stringify(Object.fromEntries(Object.entries(all).sort((a, b) => b[1] - a[1]).slice(0, MOST))));
}

/** When the reader was last with each: their direct message's newest, or when they were called on here. */
function lastWith(): (person: Person) => number {
  const called = keptJSON<Record<string, number>>(CALLED, {});
  return (person) => Math.max(person.latest ?? 0, called[person.id] ?? 0);
}

/** People found, in the order the list has them: how well each was called on, then as above. */
export function inMentionOrder(found: { person: Person; called: number; outside: boolean }[]): typeof found {
  const last = lastWith();
  return found
    .map((one, at) => ({ one, at, last: last(one.person) }))
    .sort((a, b) => a.one.called - b.one.called || Number(a.one.outside) - Number(b.one.outside) || b.last - a.last || Number(a.one.person.bot ?? false) - Number(b.one.person.bot ?? false) || a.at - b.at)
    .map(({ one }) => one);
}

// How many people stand before @here, and how many more before @channel.
const BEFORE_HERE = 2;
const BEFORE_CHANNEL = 2;
// How many groups stand before the rest of the people.
const FIRST_GROUPS = 3;

/** The whole list: its people, @here and @channel, and the groups, at most so many. */
export function withCalls(people: Suggestion[], calls: Suggestion[], groups: Suggestion[], typed: string, most: number): Suggestion[] {
  const whole = calls.filter((one) => one.call?.word === typed);
  const [here, channel] = (["here", "channel"] as const).map((word) => calls.filter((one) => one.call?.word === word && !whole.includes(one)));
  const second = BEFORE_HERE + BEFORE_CHANNEL;
  return [
    ...whole, ...people.slice(0, BEFORE_HERE), ...here!, ...people.slice(BEFORE_HERE, second), ...channel!,
    ...groups.slice(0, FIRST_GROUPS), ...people.slice(second), ...groups.slice(FIRST_GROUPS),
  ].slice(0, most);
}
