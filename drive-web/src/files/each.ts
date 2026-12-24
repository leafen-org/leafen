// One action on many items, the one way the screens do it: each item is
// tried, and what was done and what wasn't are both kept — one refused
// doesn't stop the others, nor leave the list showing as it was, nor take
// away the undo of what was done.
import { FOLDER, type DriveFile, type FileCapabilities } from "../api";
import { personNow, signInChanged, signInOf, workStopped } from "../asPerson";
import { sentences, t } from "../i18n";

export type Each<T, R> = { done: { item: T; result: R }[]; failed: { item: T; error: unknown }[] };

export async function eachItem<T, R>(items: T[], act: (item: T) => Promise<R>): Promise<Each<T, R>> {
  const outcome: Each<T, R> = { done: [], failed: [] };
  const person = personNow();
  for (const item of items) {
    try {
      // The rest isn't done as someone else who signed in meanwhile (asPerson.ts).
      if (person) signInOf(person);
      outcome.done.push({ item, result: await act(item) });
    } catch (error) {
      outcome.failed.push({ item, error });
    }
  }
  // Whoever is signed in by now hears how many were left as they were: the screen that began it went with the sign-in.
  const left = outcome.failed.filter(({ error }) => signInChanged(error)).length;
  if (left) workStopped({ items: left });
  return outcome;
}

/** What wasn't done, for after what was: how many, and why the first wasn't. */
export function notDone(failed: { error: unknown }[]): string {
  if (!failed.length) return "";
  const first = failed[0].error;
  return t("toast.notAll", { count: failed.length, message: first instanceof Error ? first.message : String(first) });
}

/** A line about what was done, with what wasn't after it. */
export function told(line: string, failed: { error: unknown }[]): string {
  return sentences([line, notDone(failed)]);
}

/** What items are, as a notice names them: folders, files, or items where they are both. */
export function kindWord(files: DriveFile[]): string {
  const folders = files.filter((file) => file.mimeType === FOLDER).length;
  return t(folders === files.length ? "toast.what.folders" : folders ? "toast.what.items" : "toast.what.files", { count: files.length });
}

/** Whether an item isn't the person's to trash but theirs to take out of its folder: one someone else put in a folder they edit. */
export const onlyTakenOut = (file: DriveFile) => file.capabilities?.canTrash === false && file.capabilities.canRemoveMyDriveParent === true;

/**
 * Whether every item can go to the trash, or out of its folder to its owner's My Drive: the menus', the bar's and the
 * keys' Delete. Out of its folder only where the list shows that folder: elsewhere what others shared leaves the views alone.
 */
export const canPutAway = (files: DriveFile[], inFolder: boolean) => files.every((file) => file.capabilities?.canTrash !== false || (inFolder && onlyTakenOut(file)));

/**
 * Whether an item's Delete is, where the list shows its folder, one "Remove" line rather than the trash and removing it
 * from view: someone else's, out of a shared drive, that the person may not trash — dimmed where they may not take it out
 * of that folder either, as a viewer or a commenter of it.
 */
export const outOfFolder = (file: DriveFile, inFolder: boolean) => inFolder && !file.ownedByMe && !file.driveId && file.capabilities?.canTrash === false;

/** Whether every item lets the person do something: the menus', the bar's and the keys' one judgment. */
export function allCan(files: DriveFile[], name: keyof FileCapabilities): boolean {
  return files.every((file) => file.capabilities?.[name] !== false);
}
