import { useLayoutEffect } from "react";
import type { GraphRow, GraphRowValue } from "@/contentGraph";
import { graphWireBounds } from "@/contentGraphWire.generated";
import { i18next } from "@/i18n";
import { countText } from "@/lib/i18n";
import { holdLeaving } from "@/lib/leavingHeld";
import { INVITED_PERSON_STATUS } from "@/lib/organizationPeopleSearch";
import { appToastStack } from "@/lib/productToast";
import { sameCell } from "@/lib/valueSteps";
import { nameKey } from "./pastedNames";
import type { PropertyCellEnvironment } from "./propertyCellTypes";

/**
 * The names a paste or a fill gives person and relation cells: those that no
 * one, or no page, bears as far as this browser knows, and the people a
 * search found since, each by its name or address as it is compared
 * (nameKey); and its lines, from 1, with words longer than their cell holds.
 */
export type PastedNames = { found: ReadonlyMap<string, string>; people: Map<string, string>; pages: Map<string, string>; tooLong: Set<number> };

// A long column names few people, asked for a few at a time; a name longer than the search takes is no one's.
const ASKED_AT_ONCE = 6, NAME_CHARACTERS = 120;
// What is pasted waits this long for the answers and is then written without them.
const WAITED_MS = 8_000;
// The names, or lines, a notice lists before "…", after how many there are.
const NAMES_SAID = 5;

/** The pastes and fills waiting for their answers, in the order made, whether one that waited is being written, and what they gave their cells. */
const waiting = new Set<{ done: Promise<void>; write(found: PastedNames["found"]): void }>(), given = new Map<string, GraphRowValue>();
let late = false;

/**
 * Reads what a paste or a fill gives its cells and writes it. One naming
 * people this browser hasn't been given — a guest no page has shown here,
 * whom a person cell's picker would find — first asks for them, as that
 * picker asks, and is then read again and written whole with them known, one
 * step of ⌘Z; two waiting are written in the order made. Any other is written
 * at once. The names left out are said once.
 */
export function writeKnowingNames<Read>(environment: PropertyCellEnvironment | undefined, read: (names: PastedNames) => Read, write: (value: Read) => void) {
  const reading = (found: PastedNames["found"]) => {
    const names: PastedNames = { found, people: new Map(), pages: new Map(), tooLong: new Set() }, value = read(names);
    return { names, done() { write(value); sayLeftOut(names); } };
  };
  const first = reading(new Map());
  const asked = environment?.snapshot.organization ? [...first.names.people.keys()].filter((name) => [...name].length <= NAME_CHARACTERS) : [];
  if (!asked.length) return first.done();
  const before = [...waiting].at(-1)?.done, leaving = holdLeaving();
  let written = () => {};
  const done = new Promise<void>((resolve) => { written = resolve; });
  const turn = { done, write(found: PastedNames["found"]) {
    if (!waiting.delete(turn)) return;
    late = true;
    try { reading(found).done(); } finally {
      late = false;
      if (!waiting.size) given.clear();
      leaving();
      // The next is written on the rows as this one leaves them, drawn.
      setTimeout(written, 16);
    }
  } };
  waiting.add(turn);
  void Promise.all([askPeople(asked, environment!), before]).then(([found]) => turn.write(found));
}

/**
 * A table left while what was pasted in it still waits writes it as far as
 * it is known, before its page goes: after it nothing could be written there.
 */
export function useWaitingPastesWritten() {
  useLayoutEffect(() => () => { for (const turn of [...waiting]) turn.write(new Map()); }, []);
}

/** The values a write gives a row: one that waited leaves a cell written in meanwhile, but by one that waited before it, as it was written last. */
export function notWrittenSince(before: GraphRow, now: GraphRow, values: GraphRow["values"]): GraphRow["values"] {
  if (!late) return values;
  return Object.fromEntries(Object.entries(values).filter(([id, value]) => {
    const cell = `${now.id}/${id}`;
    if (!sameCell(before.values[id], now.values[id]) && !(given.has(cell) && sameCell(given.get(cell), now.values[id]))) return false;
    given.set(cell, value);
    return true;
  }));
}

/** Finds each name's person as a person cell's picker does, among the same people: the first it is the name of, else the address of. */
async function askPeople(names: readonly string[], { context, operations, snapshot }: PropertyCellEnvironment) {
  const signal = AbortSignal.timeout(WAITED_MS), left = [...names], found = new Map<string, string>();
  const ask = async () => {
    for (let wanted = left.shift(); wanted !== undefined; wanted = left.shift()) {
      const answer = await operations.searchPeople({ organizationId: snapshot.organization!.id, query: wanted, limit: 50 }, { signal }, context).catch(() => null);
      const people = answer?.people ?? [];
      const person = people.find(({ displayName, status }) => (status as string) !== INVITED_PERSON_STATUS && nameKey(displayName ?? "") === wanted)
        ?? people.find(({ email }) => nameKey(email ?? "") === wanted);
      if (person?.userId) found.set(wanted, person.userId);
    }
  };
  await Promise.all(Array.from({ length: ASKED_AT_ONCE }, ask));
  return found;
}

function sayLeftOut({ people, pages, tooLong }: PastedNames) {
  const say = (key: string, left: readonly string[]) => {
    if (!left.length) return;
    const names = left.slice(0, NAMES_SAID).join(", ");
    appToastStack()?.notify(i18next.t(key, { count: left.length, names: left.length > NAMES_SAID ? `${names} …` : names,
      max: countText(graphWireBounds.textCharacters) }));
  };
  say("databaseView:pastePeopleUnfound", [...people.values()]);
  say("databaseView:pastePagesUnfound", [...pages.values()]);
  say("databaseView:pasteTooLong", [...tooLong].map((line) => countText(line)));
}
