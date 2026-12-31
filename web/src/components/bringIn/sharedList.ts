import type { SharedEntry } from "@/bringInWire.generated";
import { useEffect, useState } from "react";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";

/** What the reviewed things are for, in the order they are shown; a later Leafen's own go under "other". */
export const SHARED_USES = ["business", "customers", "team", "planning", "clubs", "study", "home"] as const;
export type SharedUse = (typeof SHARED_USES)[number] | "other";
/** Fewer of a use than this have no heading of their own. */
const USE_NAMED = 3;

export type SharedShelf = { use: SharedUse; entries: SharedEntry[]; more: boolean };

/** The shelves the reviewed list is looked through by: each use with enough in it, and what is left of the others together. */
export function shelvesOf(found: ReadonlyMap<SharedUse, { entries: SharedEntry[]; more: boolean }>): SharedShelf[] {
  const shelves: SharedShelf[] = [], rest: SharedEntry[] = [];
  let restMore = false;
  for (const use of [...SHARED_USES, "other"] as const) {
    const { entries, more } = found.get(use) ?? { entries: [], more: false };
    if (use !== "other" && (more || entries.length >= USE_NAMED)) shelves.push({ use, entries, more });
    else {
      rest.push(...entries);
      restMore ||= more;
    }
  }
  if (rest.length) shelves.push({ use: "other", entries: rest, more: restMore });
  return shelves;
}

/**
 * A picture of an entry, from this server, which shows it only as it was
 * reviewed: "" while it comes and for one that doesn't, whose place stays empty
 * with nothing said.
 */
export function useSharedPicture(entry: SharedEntry, n: number): string {
  const [shown, setShown] = useState("");
  // The address stays the same for the entry's next version.
  const { version } = entry, address = entry.pictures[n - 1] ?? "";
  useEffect(() => {
    setShown("");
    if (!address) return undefined;
    let live = true, made = "";
    // quiet: a picture that can't be had is left out, as the list says
    void fetchSignedIn(address).then((answer) => (answer.ok ? answer.blob() : null), () => null).then((picture) => {
      if (!live || !picture) return;
      made = URL.createObjectURL(picture);
      setShown(made);
    });
    return () => {
      live = false;
      if (made) URL.revokeObjectURL(made);
    };
  }, [address, version]);
  return shown;
}
