import { changeKept, readKeptAnswered } from "../../../shared-web/src/writtenHere";
import type { FirstRunStep } from "./firstRunSteps";

// A first run step passed, or the steps ended, goes to the server through a
// list kept in this browser for the account: the press is noted here first
// and leaves the list once the server has it. One the server couldn't be
// reached for stays — through a reload, in the account's other tabs — and
// goes once the server answers again, before the steps are read
// (firstRunSteps.ts), as the page's own changes go once connected
// (2026-12-02: the agents step's "나중에" pressed on a phone with the
// connection lost closed the step there, and the step came back after a
// reload and on the computer, the press never sent). Each names the round
// of the steps it was pressed in, so steps Settings brought back meanwhile
// are not passed or ended by it (internal/app/setup_routes.go).
// The list lies in localStorage, where every tab reads it at once, and on the
// disk beside the sign-ins (shared-web writtenHere.ts): Chrome writes
// localStorage to the disk a while after it is set — a minute and more once
// the site has set it many times — and a press kept only there went with a
// browser killed meanwhile, its step back at the next start. A page takes
// from the disk what the storage lost before the list first goes
// (unsentFirstRunWritesFromDisk).

/** A step done or left for later, or the steps ended (`finish`), with the round it was pressed in and when. */
export type FirstRunWrite = ({ step: FirstRunStep; done: boolean } | { finish: true }) & { round?: number; at?: number };

const storageKey = (userId: string) => `leafen:first-run-unsent:${userId}`;
const ON_DISK = "leafen-first-run-unsent";

// Where the browser keeps nothing, the list is this page's alone.
const held = new Map<string, FirstRunWrite[]>();
let pageAlone = false;

const isWrite = (value: unknown): value is FirstRunWrite => {
  if (!value || typeof value !== "object") return false;
  const write = value as Record<string, unknown>;
  if ((write.round !== undefined && typeof write.round !== "number") || (write.at !== undefined && typeof write.at !== "number")) return false;
  // A step the server doesn't know it turns down, and the press leaves the list.
  return write.finish === true || (typeof write.step === "string" && typeof write.done === "boolean");
};

/** The presses kept for the account that the server doesn't have yet, oldest first. */
export function unsentFirstRunWrites(userId: string): FirstRunWrite[] {
  if (pageAlone) return held.get(userId) ?? [];
  try {
    const kept: unknown = JSON.parse(localStorage.getItem(storageKey(userId)) ?? "[]");
    return Array.isArray(kept) ? kept.filter(isWrite) : [];
  } catch {
    return [];
  }
}

function keepList(userId: string, writes: FirstRunWrite[]) {
  held.set(userId, writes);
  void changeKept<FirstRunWrite[]>(ON_DISK, storageKey(userId), (entries) => {
    if (writes.length) entries.writes = writes;
    else delete entries.writes;
  });
  if (pageAlone) return;
  try {
    if (writes.length === 0) localStorage.removeItem(storageKey(userId));
    else localStorage.setItem(storageKey(userId), JSON.stringify(writes));
  } catch {
    // Kept for this page alone from now on.
    pageAlone = true;
  }
}

// Two presses of the same step, or two ends: the later stands for the earlier.
const sameAs = (one: FirstRunWrite, other: FirstRunWrite) => ("finish" in one && "finish" in other)
  || ("step" in one && "step" in other && one.step === other.step);

/** Notes a press at the list's end: a later press of the same step, or a second end, stands for the one before. */
export function noteFirstRunWrite(userId: string, write: FirstRunWrite) {
  keepList(userId, [...unsentFirstRunWrites(userId).filter((kept) => !sameAs(kept, write)), { ...write, at: Date.now() }]);
}

const fromDisk = new Map<string, Promise<void>>();

/**
 * Takes from the disk what the browser's storage lost of the account's list,
 * once a page, before it first goes: a press either holds is kept — of the
 * same step the one pressed last —, in the order pressed. One the server had
 * already, its leaving the list lost with the storage, goes again and is
 * answered as what the server holds stands.
 */
export function unsentFirstRunWritesFromDisk(userId: string): Promise<void> {
  let taking = fromDisk.get(userId);
  if (!taking) {
    taking = readKeptAnswered<FirstRunWrite[]>(ON_DISK, storageKey(userId)).then((entries) => {
      // A disk that didn't answer in time has what it has unknown: nothing is taken, nor written over it.
      if (!entries) return;
      const disk = Array.isArray(entries.writes) ? entries.writes.filter(isWrite) : [];
      const here = unsentFirstRunWrites(userId);
      const writes: FirstRunWrite[] = [];
      for (const write of [...here, ...disk]) {
        const at = writes.findIndex((kept) => sameAs(kept, write));
        if (at < 0) writes.push(write);
        else if ((write.at ?? 0) > (writes[at].at ?? 0)) writes[at] = write;
      }
      writes.sort((one, other) => (one.at ?? 0) - (other.at ?? 0));
      const now = JSON.stringify(writes);
      if (now !== JSON.stringify(here) || now !== JSON.stringify(disk)) keepList(userId, writes);
    }).catch(() => undefined);
    fromDisk.set(userId, taking);
  }
  return taking;
}

/** The first press the server now has, or turned down for good, leaves the list. */
export function forgetFirstRunWrite(userId: string, write: FirstRunWrite) {
  const writes = unsentFirstRunWrites(userId);
  const at = writes.findIndex((kept) => JSON.stringify(kept) === JSON.stringify(write));
  if (at >= 0) keepList(userId, [...writes.slice(0, at), ...writes.slice(at + 1)]);
}
