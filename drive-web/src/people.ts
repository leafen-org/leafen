// What people and groups are called, by what a search's words or a label's
// field hold of them: a person's account, or an address; a group's ID, after
// "group:". Whoever the screens meet is kept here by name, and one not met
// yet — in a search opened from its address — is asked for once, so a chip
// says a name and not what it goes by.
import { useEffect, useSyncExternalStore } from "react";
import { api, type Group, type Person } from "./api";
import { t } from "./i18n";

type Met = Pick<Person, "permissionId" | "displayName" | "emailAddress">;

/** The names, by what they go by: "" for one asked for and not found. Another map each time one is met. */
let names: ReadonlyMap<string, string> = new Map();
const asking = new Set<string>();
const listeners = new Set<() => void>();

const listen = (listener: () => void) => (listeners.add(listener), () => void listeners.delete(listener));
const keyOf = (key: string) => (key.includes("@") ? key.toLowerCase() : key);
const GROUP = "group:";
/** What a search's words hold of a group. */
export const groupKey = (group: Group) => GROUP + group.groupId;

function keep(found: [string, string][]): void {
  const fresh = found.filter(([key, name]) => key && names.get(key) !== name && (name || !names.has(key)));
  if (!fresh.length) return;
  names = new Map([...names, ...fresh]);
  for (const listener of listeners) listener();
}

/** Keeps the names of people and groups met, by each thing they go by. */
export function meet(people: Met[], groups: Group[] = []): void {
  keep([
    ...people.flatMap(({ permissionId, displayName, emailAddress }): [string, string][] => {
      const name = displayName || emailAddress;
      return name ? [[permissionId, name], [keyOf(emailAddress), name]] : [];
    }),
    ...groups.map((group): [string, string] => [groupKey(group), group.displayName]),
  ]);
}

/** The people and groups the drive finds by what is typed, met as they come. */
export async function findPeople(text: string): Promise<{ people: Person[]; groups: Group[] }> {
  const { people, groups = [] } = await api.people(text);
  meet(people, groups);
  return { people, groups };
}

/** Asks for those not met yet: accounts and groups together, by their IDs, and each address as one is typed. */
async function ask(keys: string[]): Promise<void> {
  const left = keys.filter((key) => key && !names.has(key) && !asking.has(key));
  for (const key of left) asking.add(key);
  const [written, held] = [left.filter((key) => key.includes("@")), left.filter((key) => !key.includes("@"))];
  const groups = held.filter((key) => key.startsWith(GROUP)).map((key) => key.slice(GROUP.length));
  const ids = held.filter((key) => !key.startsWith(GROUP));
  const answers = [...(held.length ? [api.peopleNamed(ids, groups)] : []), ...written.map((address) => api.people(address))];
  const said = await Promise.allSettled(answers.map((answer) => answer.then(({ people, groups }) => meet(people, groups))));
  // One the drive doesn't find is asked for no more; where it couldn't say, they are asked for the next time they show.
  if (said.every(({ status }) => status === "fulfilled")) keep(left.map((key) => [key, names.get(key) ?? ""]));
  for (const key of left) asking.delete(key);
}

/** The name of one met, "" for one who isn't. */
export const nameOf = (key: string): string => names.get(keyOf(key)) ?? "";

/** What each of those held is called: their name, or while there is none the address, or that nobody knows them. */
export function useNames(held: readonly string[]): (key: string) => string {
  const now = useSyncExternalStore(listen, () => names);
  const wanted = held.map(keyOf).join("\n");
  useEffect(() => void ask(wanted.split("\n")), [wanted]);
  return (key) => {
    const name = now.get(keyOf(key));
    return name || (key.includes("@") ? key : name === undefined ? "…" : t("people.unknown"));
  };
}
