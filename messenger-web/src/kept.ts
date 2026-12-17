// What this browser remembers of a person's use of the messenger — the
// places opened lately, the emoji picked most, a band they closed, a panel's
// width — kept under that person, so whoever signs in here next finds their
// own and never another's. What a screen draws before anyone is known (its
// colors, palette.ts) and a computer's own devices (a microphone) are not
// kept here.
import { useSyncExternalStore } from "react";

let person = "";
const watching = new Set<() => void>();
const changed = () => watching.forEach((look) => look());

/** Whose things are kept and read from now on: the person signed in. */
export function keepFor(id: string) {
  person = id;
  changed();
}

const keyOf = (name: string) => `leafen-messenger:${person}:${name}`;

/** What is kept under a name for the person signed in, null for nothing. */
export function kept(name: string): string | null {
  if (!person) return null;
  try {
    return localStorage.getItem(keyOf(name));
  } catch {
    return null;
  }
}

/** Keeps a value under a name for the person signed in; null lets it go. A
 * browser that keeps nothing goes on without it. */
export function keep(name: string, value: string | null) {
  if (!person) return;
  try {
    if (value === null) localStorage.removeItem(keyOf(name));
    else localStorage.setItem(keyOf(name), value);
  } catch {
    // Nothing is kept here.
  }
  changed();
}

/** Who is signed in, as a screen shows it: "" until they are known. */
export function useSignedInID(): string {
  return useSyncExternalStore(watch, () => person);
}

/** A kept value as a screen shows it: null until the person is known too. */
export function useKept(name: string): string | null {
  return useSyncExternalStore(watch, () => kept(name));
}

function watch(look: () => void) {
  watching.add(look);
  return () => void watching.delete(look);
}

/** A kept value that is JSON, or what stands for none. */
export function keptJSON<T>(name: string, none: T): T {
  try {
    return (JSON.parse(kept(name) ?? "null") as T | null) ?? none;
  } catch {
    return none;
  }
}
