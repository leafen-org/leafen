// The name an editor locks a file by. It is kept in this browser while the
// file is locked by it, so that where the lock could not be let go — the
// network gone as the page closed, the browser killed — the next to open the
// file here, or to send what was changed in it, goes on with the same lock
// instead of finding the file held by someone: themself. One editor of a file
// at a time here takes it, held by the browser's own lock of that name. Kept
// on the disk before the lock is taken (shared-web writtenHere.ts): kept in
// localStorage, which Chrome writes to the disk a while later, it could go
// with a browser killed within the minute, and the file opened again here was
// held by its own lost name till the lock lapsed.
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { changeKept, readKept } from "@leafen/shared-web/writtenHere";

const NAMES = "leafen-office-lock-names";
/** Where an earlier version kept a file's name, taken in as it is next asked for. */
const keptBefore = (fileId: string) => `leafen:office:lock:${fileId}`;
const editorOf = (fileId: string) => `leafen-office-${fileId}`;

const before = (fileId: string, forget = false): string | null => {
  try {
    if (forget) window.localStorage.removeItem(keptBefore(fileId));
    return forget ? null : window.localStorage.getItem(keptBefore(fileId));
  } catch {
    return null;
  }
};

/** The name the file was last locked by here, or a new one — on the disk once it is answered. */
const left = async (fileId: string): Promise<string> => {
  const kept = (await readKept<string>(NAMES, ""))[fileId];
  if (kept) return kept;
  const name = before(fileId) ?? randomUUID();
  if (await changeKept<string>(NAMES, "", (names) => void (names[fileId] = name))) before(fileId, true);
  return name;
};

/** The name to lock a file by, held as the one editor of it in this browser until `until` settles; a new one where another page here has it. */
export function lockName(fileId: string, until: Promise<void>): Promise<string> {
  if (!navigator.locks) return Promise.resolve(randomUUID());
  return new Promise((named) => {
    void navigator.locks.request(editorOf(fileId), { ifAvailable: true }, async (held) => {
      named(held ? await left(fileId).catch(() => randomUUID()) : randomUUID());
      return held ? until : undefined;
    }).catch(() => named(randomUUID()));
  });
}

/** Whether an editor in this browser has the file. */
export const openHere = async (fileId: string): Promise<boolean> =>
  Boolean((await navigator.locks?.query().catch(() => null))?.held?.some(({ name }) => name === editorOf(fileId)));

/** Does something with a file that no editor in this browser has, by the name it was last locked by here; null where one has it. */
export async function whereFree<T>(fileId: string, work: (lock: string) => Promise<T>): Promise<T | null> {
  if (!navigator.locks) return work(randomUUID());
  return navigator.locks.request(editorOf(fileId), { ifAvailable: true }, async (held) => (held ? work(await left(fileId)) : null));
}

/** The drive has let the lock go: its name is no more. */
export function lockGone(fileId: string, name: string): void {
  void changeKept<string>(NAMES, "", (names) => {
    if (names[fileId] === name) delete names[fileId];
  });
}

/** The drive holds the lock by that name again, taken back after it was let go of: it is kept again. */
export function lockKept(fileId: string, name: string): void {
  void changeKept<string>(NAMES, "", (names) => void (names[fileId] = name));
}
