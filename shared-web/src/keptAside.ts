// What is kept of a file on this device (writtenHere.ts) has one place, which the next kept of it takes. That one has in it
// what was there: its page opened the file with it, or is the page that kept it. A page this device didn't answer as it
// opened — its database opening late, a read that failed — hasn't, nor has one in another tab: put in its place, what
// was there was gone, in the file nowhere, nor in a copy (2026-12-29). So it is moved beside, whole, as the other takes
// its place, whichever way that comes: from a page that is there, or as one left it (writtenAsLeft.ts). It stays there
// till the drive has it (office-web leftSaves.ts, enteredCells.ts): one place for each page's that kept some.
export const UNSENT_SAVES = "leafen-office-unsent-saves";
export const ENTERED_CELLS = "leafen-office-entered-cells";

/** A save by the name it went by, and those of other pages it has in it (office-web saveNames.ts). */
type Save = { save: string; unheard?: readonly string[]; /** Whose; one an earlier version kept says no one's. */ by?: string };
/** Cells entered by a page, the looks they were given and what else was done, `unread` where that couldn't read what was here before. */
type Cells = { page?: string; unread?: boolean; cells?: readonly unknown[]; looks?: readonly unknown[]; steps?: readonly unknown[] };

const partsOf = (name: string): [string, number] => {
  const [, opening, nth] = /^(.+)\.(\d+)$/u.exec(name) ?? [];
  return opening ? [opening, Number(nth)] : [name, 0];
};
/** The opening of its file a save was made in. */
export const openingOf = (name: string): string => partsOf(name)[0];
/** Whether what a save by one name wrote has in it what one by the other did: itself, or one before it of its opening. */
export const hasIn = (name: string, other: string): boolean => openingOf(name) === openingOf(other) && partsOf(name)[1] >= partsOf(other)[1];
/** Whether a save has in it what the one by that name wrote, whichever page made that. */
export const savesIn = ({ save, unheard = [] }: Save, other: string): boolean => [save, ...unheard].some((one) => hasIn(one, other));

/** Where what is moved beside is kept: of a file, by the page's opening it is of, whose later has the earlier in it. */
export const asideAs = (fileId: string, of: string): string => `earlier:${fileId}:${of}`;
/** The file an entry is of, whether in its place or beside it. */
export const fileOfEntry = (entry: string): string => /^earlier:(.+):[^:]+$/u.exec(entry)?.[1] ?? entry;

/** Whether what comes says only that a page left none: what is there of its own is to go, and another's to move beside. */
export const leftNone = (name: string, comes: unknown): boolean =>
  name === ENTERED_CELLS && (comes as Cells | undefined)?.cells?.length === 0 && !(comes as Cells).looks?.length && !(comes as Cells).steps?.length;

/** Where what is `there` of a file goes as `comes` takes its place; null where that has it in it, or takes no place of it. */
export function asideOf(name: string, fileId: string, there: unknown, comes: unknown): string | null {
  if (!there || !comes) return null;
  if (name === UNSENT_SAVES) {
    const before = there as Save;
    return before.by && savesIn(comes as Save, before.save) ? null : asideAs(fileId, openingOf(before.save));
  }
  if (name === ENTERED_CELLS) {
    const { page = "before" } = there as Cells, now = comes as Cells;
    return now.unread && page !== now.page ? asideAs(fileId, page) : null;
  }
  return null;
}
