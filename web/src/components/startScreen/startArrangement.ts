// Where each place of the start screen stands, worked out from what the
// person keeps (startScreenApi.ts) and the places there are to show: the
// screen's, which knows what the server runs and which apps the person may
// open before and apart from that order.

import type { StartScreenOffered } from "./startScreenApi";

/** What the person keeps of their start screen: the order of its places and those they hid — and the services offered them, if any. */
export type Arrangement = { order: readonly string[]; hidden: readonly string[]; unread: Readonly<Record<string, number>>; offered?: readonly StartScreenOffered[] };

export const NO_ARRANGEMENT: Arrangement = { order: [], hidden: [], unread: {} };

/** The places on the grid and those hidden, each in the person's order; one they haven't ordered, as an app just installed, comes last. */
export function arranged<T extends { id: string }>(places: readonly T[], { order, hidden }: Arrangement): { shown: T[]; hidden: T[] } {
  const at = new Map(order.map((id, index) => [id, index]));
  const ordered = [...places].sort((one, other) => (at.get(one.id) ?? order.length) - (at.get(other.id) ?? order.length));
  return { shown: ordered.filter(({ id }) => !hidden.includes(id)), hidden: ordered.filter(({ id }) => hidden.includes(id)) };
}

/**
 * The whole order once a place of the grid goes to `to` among those shown,
 * the hidden ones keeping where they stand among the rest: each place shown
 * takes the next of the slots the shown ones hold.
 */
export function movedTo(whole: readonly string[], shown: readonly string[], id: string, to: number): string[] {
  const next = shown.filter((each) => each !== id);
  next.splice(Math.max(0, Math.min(to, next.length)), 0, id);
  const slots = new Set(next);
  let taken = 0;
  const order = whole.map((each) => (slots.has(each) ? next[taken++] : each));
  return [...order, ...next.slice(taken)];
}

/** The places whose name holds the words typed, for the search: those that start with them first, by their letters or their first consonants. */
export function found<T extends { name: string }>(places: readonly T[], words: string): T[] {
  const typed = words.trim().toLocaleLowerCase();
  if (!typed) return [];
  const begins = (name: string) => name.startsWith(typed) || initials(name).startsWith(typed);
  const starts = (name: string) => (begins(name) ? 0 : name.split(/\s+/u).some(begins) ? 1 : 2);
  return places
    .map((place) => ({ place, name: place.name.toLocaleLowerCase() }))
    .filter(({ name }) => name.includes(typed) || initials(name).includes(typed))
    .sort((one, other) => starts(one.name) - starts(other.name))
    .map(({ place }) => place);
}

// A Korean name is found by the first consonants of its syllables too ("ㅁㅅㅈ" finds "메신저").
const CHOSEONG = "ㄱㄲㄴㄷㄸㄹㅁㅂㅃㅅㅆㅇㅈㅉㅊㅋㅌㅍㅎ";
function initials(name: string): string {
  return [...name].map((letter) => {
    const syllable = letter.charCodeAt(0) - 0xac00;
    return syllable >= 0 && syllable < 11172 ? CHOSEONG[Math.floor(syllable / 588)] : letter;
  }).join("");
}
