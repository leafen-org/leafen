import { changeMadeOf, type ChangeMade } from "./pageStateMade";

/**
 * A row's page archived, or brought back (`archived` false), as it is kept on
 * this device (rowValuesKept.ts sendRowArchive): by whom, and when it was
 * pressed (pageStateMade.ts).
 */
export interface NativeRowArchive extends ChangeMade {
  archived: boolean;
  by: string;
}

/** A row's page locked for everyone, or unlocked (`locked` false), kept the same (sendRowLock). */
export interface NativeRowLock extends ChangeMade {
  locked: boolean;
  by: string;
}

/** The archive a kept change holds; a RangeError for one whose shape doesn't read. */
export function rowArchiveOf(value: unknown): NativeRowArchive {
  const { on, ...rest } = rowStateOf(value, "archived");
  return { archived: on, ...rest };
}

/** The lock a kept change holds, read the same. */
export function rowLockOf(value: unknown): NativeRowLock {
  const { on, ...rest } = rowStateOf(value, "locked");
  return { locked: on, ...rest };
}

function rowStateOf(value: unknown, name: "archived" | "locked") {
  const kept = value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : {};
  const on = kept[name], { by } = kept, { at, after } = changeMadeOf(kept);
  if (typeof on !== "boolean" || at === undefined || typeof by !== "string") throw new RangeError(`Row ${name} is not one row's.`);
  return { on, at, by, ...(after ? { after } : {}) };
}
