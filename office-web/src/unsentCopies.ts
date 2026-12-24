// What an editor changed in a file the person can no longer reach — their
// access to it changed, or it was deleted for good — goes into a copy in their
// My Drive (fileFate.tsx). It is kept on this device first (shared-web
// writtenHere.ts, on the disk once it is told done), so that a browser that
// goes, or a drive that can't be reached, before the copy is made loses none
// of it; the copy made, it goes. One kept by a page that went before it could
// make its copy is made as the next office page of the person's opens, or as
// the network comes back — once, whichever of their pages gets to it first.
// The copy has what the drive kept beside the file, as known as it is kept here (keptBeside.ts): the file may be out of
// reach by the time it is made.
import { changeWrittenEntries, readWrittenEntry, writtenEntries } from "@leafen/shared-web/writtenHere";
import { uploadFile } from "./api";
import { copyName } from "./copyName";
import { takenAlong } from "./keptBeside";
import { signedInAs } from "./whose";

const NAME = "leafen-office-unsent-copies";
type Unsent = { name: string; type: string; bytes: Uint8Array; beside?: Record<string, string> };
export type Copied = { id: string; name: string };

/** One page at a time makes the copies of what is kept, so none is made twice. */
const alone = <T>(user: string, work: () => Promise<T>): Promise<T> =>
  typeof navigator.locks === "undefined" ? work() : (navigator.locks.request(`${NAME}:${user}`, work) as Promise<T>);

/** Makes the copy of what is kept under `entry` and lets it go: the copy, or null where it still waits. */
async function send(user: string, entry: string): Promise<Copied | null> {
  const unsent = await readWrittenEntry<Unsent>(NAME, user, entry);
  if (!unsent?.bytes || !signedInAs(user)) return null;
  const made = await uploadFile(new File([unsent.bytes as BlobPart], unsent.name, { type: unsent.type }), undefined, unsent.beside).catch(() => null);
  if (made) await changeWrittenEntries<Unsent>(NAME, user, [entry], (all) => void delete all[entry]);
  return made && { id: made.id, name: made.name };
}

/**
 * Keeps what couldn't be saved in a file in a copy of the person's own:
 * answers the copy, "waits" where it is kept on this device till it can be
 * made, and "lost" where this device couldn't keep it either.
 */
export async function keepInCopy(user: string, fileId: string, bytes: Uint8Array, name: string, type: string, locale?: string): Promise<Copied | "waits" | "lost"> {
  const entry = `${fileId}:${Date.now()}`;
  const beside = await takenAlong(fileId, locale);
  const kept = await changeWrittenEntries<Unsent>(NAME, user, [entry], (all) => void (all[entry] = { name: copyName(name), type, bytes, beside }));
  if (!kept) {
    if (!signedInAs(user)) return "lost";
    const made = await uploadFile(new File([bytes as BlobPart], copyName(name), { type }), undefined, beside).catch(() => null);
    return made ? { id: made.id, name: made.name } : "lost";
  }
  return (await alone(user, () => send(user, entry))) ?? "waits";
}

/** Makes the copies a page that went left kept here, now and as the network comes back. Answers how to stop. */
export function sendKeptCopies(user: string): () => void {
  const all = () => void alone(user, async () => {
    for (const entry of await writtenEntries(NAME, user)) if (!(await send(user, entry))) return;
  }).catch(() => undefined);
  all();
  window.addEventListener("online", all);
  return () => window.removeEventListener("online", all);
}
