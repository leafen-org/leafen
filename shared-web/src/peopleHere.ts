// Who of those a file names is here, for whose a comment in it is (the office's comment-writers.js): of accounts, by their
// numbers, those this server hasn't, and of names, those no account but the person's own has. It is asked as the person
// (GET /drive/v3/people), who may be let find not everyone: a name is no one's then only where that is known.

type Answer = { people?: { displayName: string }[]; unknownIds?: string[]; notEveryone?: boolean };
export type PeopleHere = { strangers: string[]; free: string[] };

/** How many accounts are asked for at once, and how many names in all: more of them stay somebody's. */
const atOnce = 200, mostNames = 40;

export async function peopleHere(get: (path: string) => Promise<Response>, accounts: string[], names: string[]): Promise<PeopleHere> {
  const asked = async (query: [string, string][]): Promise<Answer | null> => {
    const answer = await get(`/drive/v3/people?${new URLSearchParams(query)}`).catch(() => null);
    return answer?.ok ? ((await answer.json().catch(() => null)) as Answer | null) : null;
  };
  const strangers: string[] = [];
  for (let from = 0; from < accounts.length; from += atOnce) strangers.push(...((await asked(accounts.slice(from, from + atOnce).map((id) => ["id", id])))?.unknownIds ?? []));
  const free = await Promise.all(names.slice(0, mostNames).map(async (name) => {
    if (!name.trim()) return name;
    // The person asking is in no answer.
    const list = await asked([["query", name]]);
    return list && !list.notEveryone && !list.people?.some(({ displayName }) => displayName === name) ? name : null;
  }));
  return { strangers, free: free.filter((name) => name !== null) };
}
