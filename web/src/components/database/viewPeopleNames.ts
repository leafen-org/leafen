import { useSyncExternalStore } from "react";
import { appDirectoryRevision, subscribePeopleDirectory } from "@/lib/peopleDirectory";

/*
 * People's names come after the rows that name them — a guest's is asked for
 * once a view shows them — and change while it stands. What groups or orders
 * rows by names and keeps what it worked out reads this with what else it
 * keeps it by, so it is worked out again as they do: a group's head said
 * "알 수 없는 사용자" until the page was opened again, and a formula's groups of two
 * people not named yet stayed one.
 */

type Read = { type: string } | null | undefined;

// The properties whose groups and order go by people's names, a formula's and a rollup's reading them.
const NAMING_PEOPLE: ReadonlySet<string> = new Set(["person", "created_by", "last_edited_by", "formula", "rollup"]);
const namesPeople = (properties: readonly Read[]) => properties.some((property) => !!property && NAMING_PEOPLE.has(property.type));

/** Changes as the names these properties' groups or order go by do; 0 where they name no one. */
export function peopleNamesRead(...properties: readonly Read[]) {
  return namesPeople(properties) ? appDirectoryRevision() : 0;
}

/** The same, the component drawn again as they change. */
export function usePeopleNamesRead(...properties: readonly Read[]) {
  const read = () => peopleNamesRead(...properties);
  return useSyncExternalStore(namesPeople(properties) ? subscribePeopleDirectory : noSubscription, read, read);
}

const noSubscription = () => () => undefined;
