type Named = { displayName?: string | null };

/** A name as two people share it: its spaces around it and its case aside. */
const sharedName = (name: string | null | undefined) => name?.trim().toLocaleLowerCase() ?? "";

// Who is known under each name, for the people last asked about: a new map each time they change.
let known: { of: ReadonlyMap<string, Named>; byName: Map<string, Named[]> } | null = null;

/**
 * Everyone among `people` with this person's name, themselves with them;
 * none for a person without one. The people are gone through once, not for
 * each person named: with 3,000 members of an organization read, each press
 * in its settings went through them for every name it drew, 0.3 s at CPU ×2
 * (2026-12-13).
 */
export function namesakesOf<Person extends Named>(people: ReadonlyMap<string, Person>, person: Named | undefined): readonly Person[] {
  const name = sharedName(person?.displayName);
  if (!name) return [];
  if (known?.of !== people) {
    const byName = new Map<string, Person[]>();
    for (const one of people.values()) {
      const same = byName.get(sharedName(one.displayName));
      if (same) same.push(one); else byName.set(sharedName(one.displayName), [one]);
    }
    known = { of: people, byName };
  }
  return (known.byName.get(name) ?? []) as Person[];
}
