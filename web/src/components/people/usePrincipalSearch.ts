import { useEffect, useRef, useState } from "react";
import { serverBeforePlatform } from "@/lib/earlierServer";
import { errorField } from "@/lib/errorField";
import { organizationBounds } from "@/organizationWire.generated";
import { usePeopleSearch } from "./PeopleSearchFailed";

// Typed on, the server is asked once the letters rest.
const ASK_AFTER_MS = 150;

/**
 * The people and groups a list to invite from is short of: it is read a
 * hundred at a time, and while more are left (`partial`) what is `typed` is
 * looked for on the server too (`find`). A share window looked in the hundred
 * it had, and offered "<name>@gmail.com" for a colleague past them
 * (2026-12-13).
 *
 * `people` are all found since the list was shown, for the list to look in
 * beside its own; `holds` tells one the answer for what is typed now gave,
 * which the server reads a name being typed by as well (a Hangul syllable
 * begun). `waiting` is true until that answer, or its failure: the list then
 * says neither "no one" nor what it offers instead of one. A server of an
 * earlier release looks for no one by name — it would answer with the people
 * the list has — and isn't asked.
 */
export function usePrincipalSearch<T extends { principalType: string; principalId: string }>({ typed, partial, find }: {
  typed: string; partial: boolean; find(words: string, signal: AbortSignal): Promise<readonly T[]>;
}) {
  const words = typed.trim();
  const asks = partial && !serverBeforePlatform() && words !== "" && Array.from(words).length <= organizationBounds.peopleQueryRunes;
  const [people, setPeople] = useState<readonly T[]>([]);
  const [answer, setAnswer] = useState<{ words: string; keys: ReadonlySet<string> } | null>(null);
  const search = usePeopleSearch(words), finding = useRef(find);
  finding.current = find;
  useEffect(() => {
    if (!asks) return undefined;
    const controller = new AbortController();
    const found = (next: readonly T[]) => {
      const keys = new Set(next.map(principalKey));
      setPeople((current) => [...next, ...current.filter((person) => !keys.has(principalKey(person)))]);
      setAnswer({ words, keys });
      search.settled(false);
    };
    const timer = window.setTimeout(() => {
      finding.current(words, controller.signal).then(
        (next) => { if (!controller.signal.aborted) found(next); },
        (error: unknown) => {
          if (controller.signal.aborted) return;
          // One refused this reader is answered with no one.
          const status = errorField(error, "status");
          if (status === 403 || status === 404) found([]); else search.settled(true);
        },
      );
    }, ASK_AFTER_MS);
    return () => { window.clearTimeout(timer); controller.abort(); };
  }, [asks, words, search.settled, search.turn]);
  return {
    people, search,
    waiting: asks && !search.failed && answer?.words !== words,
    holds: (person: T) => answer?.words === words && answer.keys.has(principalKey(person)),
  };
}

/** A person or a group by its kind and ID, as a list of both tells them apart. */
export function principalKey(principal: { principalType: string; principalId: string }) {
  return `${principal.principalType}:${principal.principalId}`;
}

/** A list's own people and groups with those found past it, each once. */
export function withPrincipalsFound<T extends { principalType: string; principalId: string }>(listed: readonly T[], found: readonly T[]): T[] {
  if (!found.length) return [...listed];
  const keys = new Set(listed.map(principalKey));
  return [...listed, ...found.filter((person) => !keys.has(principalKey(person)))];
}
