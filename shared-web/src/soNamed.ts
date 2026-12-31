// A list that a few letters narrow lights its first row, and Enter picks it. In the order such a list always has, the one
// named just what is typed may stand under others that only hold the same words: "Done" typed whole and Enter picked
// "Done by others". So the one so named comes first, however many hold its name, and the rest follow as the list has
// them. Every service's lists ask it here.

/** What a thing in a list goes by: its name, or the one shown first and then its others. */
type Names = string | undefined | readonly (string | undefined)[];

/** What is typed; several where it may be written in more ways than one, as typed first. */
type Typed = string | readonly string[];

/** Words with neither their letters' case nor whether these are kept whole or in parts (as a Mac's file names keep Hangul). */
export const foldedWords = (text: string): string => text.normalize("NFC").toLowerCase().normalize("NFC");

/** A name, and what is typed for one, as they are compared: folded, without the spaces round it. */
export const nameForm = (text: string): string => foldedWords(text).trim();

const formsOf = (typed: Typed) => (typeof typed === "string" ? [typed] : typed).map(nameForm);
const listOf = (names: Names) => (typeof names === "object" ? names : [names]).map((name) => name ?? "");

/** How near it is to being named so: its shown name letter for letter, that name but for its form, another name of its, or none. */
function nearness(names: readonly string[], typed: Typed, forms: readonly string[]): 0 | 1 | 2 | 3 {
  const so = names.findIndex((name) => forms.includes(nameForm(name)));
  if (so) return so < 0 ? 3 : 2;
  return names[0]!.trim() === (typeof typed === "string" ? typed : typed[0]!).trim() ? 0 : 1;
}

/** Whether a name is just what is typed; none is with nothing typed. */
export const isNamedSo = (name: string | undefined, typed: Typed): boolean => {
  const form = nameForm(name ?? "");
  return form !== "" && formsOf(typed).includes(form);
};

/** Whether a name holds what is typed; any does with nothing typed. */
export const nameHolds = (name: string | undefined, typed: Typed): boolean => {
  const form = nameForm(name ?? "");
  return formsOf(typed).some((words) => form.includes(words));
};

/** What a list has found for what is typed, in its own order but for the one so named, which comes first. One listed under
 * its group (`groupOf`) brings the group with it, whole. */
export function soNamedFirst<One>(found: readonly One[], typed: Typed, namesOf: (one: One) => Names, groupOf?: (one: One) => unknown): One[] {
  const forms = formsOf(typed);
  if (!forms[0]) return [...found];
  const placed = found.map((one) => ({ one, near: nearness(listOf(namesOf(one)), typed, forms), group: groupOf?.(one) }));
  if (placed.every(({ near }) => near === 3)) return [...found];
  const groups = new Map<unknown, { near: number; at: number }>();
  for (const { near, group } of placed) {
    const held = groups.get(group);
    if (!held) groups.set(group, { near, at: groups.size });
    else held.near = Math.min(held.near, near);
  }
  const order = (group: unknown) => groups.get(group)!;
  return placed.sort((a, b) => order(a.group).near - order(b.group).near || order(a.group).at - order(b.group).at || a.near - b.near).map(({ one }) => one);
}

/** Those of a list whose names hold what is typed (all of them with nothing typed), the one so named first (soNamedFirst). */
export function foundByName<One>(all: readonly One[], typed: Typed, namesOf: (one: One) => Names, groupOf?: (one: One) => unknown): One[] {
  const forms = formsOf(typed);
  if (!forms[0]) return [...all];
  return soNamedFirst(all.filter((one) => listOf(namesOf(one)).some((name) => forms.some((words) => nameForm(name).includes(words)))), typed, namesOf, groupOf);
}

/** The same of a list in parts, each under its heading, with what was found of each: the part holding the one so named comes
 * first, and that one first in it. A part nothing was found of is left out. */
export function partsSoNamedFirst<Part, One>(parts: readonly (readonly [Part, readonly One[]])[], typed: Typed, namesOf: (one: One) => Names): [Part, One[]][] {
  const lines = parts.flatMap(([part, found]) => found.map((one) => ({ part, one }))), ordered = new Map<Part, One[]>();
  for (const { part, one } of soNamedFirst(lines, typed, (line) => namesOf(line.one), (line) => line.part)) {
    if (ordered.has(part)) ordered.get(part)!.push(one);
    else ordered.set(part, [one]);
  }
  return [...ordered];
}
