// What the cells last copied in a workbook hold, for a paste in another
// workbook opened in this browser. The clipboard has them as they show, in
// the workbook's own locale: a number rounded, 01/02/2020 the first of
// February in one workbook and the second of January in another. What a
// cell holds beyond that goes on no clipboard, which every page and program
// reads: the spreadsheet's engine writes it out as a record, which is kept
// here, over the last one, and takes it back with the words it is of.
//
// Beside it stand the cells themselves, a small workbook of theirs (office-web menus/carriedCells.ts), by which another
// workbook gets their formulas, formats and rules too.
//
// A person's, both go with their sign-in, however it ends (keptByServices.ts).

/** Its name in the browser's storage: the engine reads it there itself as the keys paste. */
const COPIED = "gridcraft.copied";
/** The small workbook's, which only the pages read. */
const CARRIED = "leafen:office:copied-cells";

/** Whose it is, written at the record's end, where the engine passes it over. */
const by = (user: string) => `,"by":${JSON.stringify(user)}}`;

/** Keeps the record of what was copied just now; with none, the last one goes, which was of other cells. The cells carried go with the record they were of. */
export function keepCopiedCells(record: string | undefined, user: string): void {
  keepCarriedCells(undefined, user);
  try {
    if (record?.endsWith("}")) localStorage.setItem(COPIED, record.slice(0, -1) + by(user));
    else localStorage.removeItem(COPIED);
  } catch {
    // No room for it, or no storage: the cells go by their words, and not by an earlier copy's record.
    forgetCopiedCells();
  }
}

/** The record kept last, if any: the engine tells whether it is of the words pasted. */
export function copiedCells(): string | undefined {
  try {
    return localStorage.getItem(COPIED) ?? undefined;
  } catch {
    return undefined;
  }
}

/** Keeps the copied cells' small workbook, JSON of an object, over the last one; with none, or where it finds no room, there is none. */
export function keepCarriedCells(carried: string | undefined, user: string): void {
  try {
    if (carried?.endsWith("}")) return localStorage.setItem(CARRIED, carried.slice(0, -1) + by(user));
  } catch {
    // The cells go by their words and the record then.
  }
  try {
    localStorage.removeItem(CARRIED);
  } catch {
    // Without storage there is none.
  }
}

/** The small workbook kept last, if any. */
export function carriedCells(): string | undefined {
  try {
    return localStorage.getItem(CARRIED) ?? undefined;
  } catch {
    return undefined;
  }
}

/** Lets go of both; with `stays`, only where they are of none of these people. */
export function forgetCopiedCells(stays: readonly string[] = []): void {
  for (const key of [COPIED, CARRIED]) {
    try {
      const kept = localStorage.getItem(key);
      if (kept !== null && !stays.some((user) => kept.endsWith(by(user)))) localStorage.removeItem(key);
    } catch {
      // Without storage there is none.
    }
  }
}
