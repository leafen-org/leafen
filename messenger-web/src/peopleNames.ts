// Every name a person goes by — their full one and the one they show —, so
// they are found by either wherever a name is typed, as in Slack, whichever
// of the two the screens show (quick.ts: shownName).
// What their profiles say in the fields their organization shows in search
// (users.list's profile.fields) finds them too, as Slack's "검색에 표시" does
// — though it is no name of theirs to show.
const known = new Map<string, string[]>();
const searched = new Map<string, string[]>();

type Read = { id: string; name?: string; real_name?: string; profile?: { fields?: Record<string, { value?: string; alt?: string }> | null } };

/** Notes people's names as they are read, and what finds them besides where the list says. */
export function keepNames(people: Read[]) {
  for (const one of people) {
    known.set(one.id, [...new Set([one.name, one.real_name].filter((name): name is string => Boolean(name)))]);
    // A person read alone (a change of theirs) says nothing of their fields: what was read stays.
    if (one.profile && "fields" in one.profile) {
      searched.set(one.id, Object.values(one.profile.fields ?? {}).flatMap((field) => [field.value, field.alt]).filter((word): word is string => Boolean(word)));
    }
  }
}

/** What finds a person besides their names, in lower case. */
export const searchedWords = (id: string) => (searched.get(id) ?? []).map((word) => word.toLowerCase());

const namesOf = (one: { id: string; name: string }) => [one.name, ...(known.get(one.id) ?? []).filter((name) => name !== one.name)];

/** The name of theirs that isn't the one shown, "" when there is none. */
export const otherName = (one: { id: string; name: string }) => namesOf(one)[1] ?? "";

/** Whether any name of theirs holds what is typed (in lower case). */
export const calledBy = (one: { id: string; name: string }, typed: string) =>
  !typed || namesOf(one).some((name) => name.toLowerCase().includes(typed)) || searchedWords(one.id).some((word) => word.includes(typed));

/** Whether any name of theirs, or a word in it, begins with what is typed. */
export const begunBy = (one: { id: string; name: string }, typed: string) =>
  [...namesOf(one).map((name) => name.toLowerCase()), ...searchedWords(one.id)].some((name) => name.startsWith(typed) || name.split(/\s+/).some((word) => word.startsWith(typed)));
