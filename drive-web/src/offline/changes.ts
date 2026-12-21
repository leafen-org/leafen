// What was made and changed without the server, and sending it once the
// server answers again: a new file is put in its folder; one changed is sent
// by the office's own page, which knows whether someone saved another
// version meanwhile and keeps both then, in a copy. One at a time, by one
// tab; what can't go now stays for the next time. It goes as who made it
// (asPerson.ts): once someone else signs in, the rest waits here for them.
// Files are kept and read at the worker's addresses (public/sw.js).
import { madeHere, readList } from "@leafen/shared-web/offlineKept";
import { api, ApiError, upload, type DriveFile } from "../api";
import { personNow } from "../asPerson";
import { askOffice } from "../files/officeOutOfSight";
import { readDriveAnswer, saidOf } from "../refusals";

const CHANGES = "/drive/offline/v1/changes";
const FILES = "/drive/offline/v1/files";
/** How long the office has to send one file. */
const SEND_WAIT = 3 * 60_000;

export type Change = { fileId: string; over: string; savedTime: string; facts: DriveFile };
/** What became of one sent: in the drive, in a copy beside another version, or not yet. */
export type Sent = { change: Change; how: "saved" | "copied" | "failed"; why?: string };

/** What the worker answered, or null without one: an address it has is the server's page then. */
const fromWorker = (response: Response): Response | null => (response.headers.has("X-Leafen-Device") ? response : null);

export async function changesHere(): Promise<Change[]> {
  const answer = fromWorker(await fetch(CHANGES));
  return answer ? (readDriveAnswer(await answer.text()) as { changes: Change[] }).changes : [];
}

/** Keeps a new file here until the drive has it; its facts with the name this device knows it by. */
export async function makeHere(file: File, parent: string): Promise<DriveFile> {
  // The worker keeps it as the list's owner's.
  if ((await readList())?.owner !== personNow()) throw new Error("what is kept on this device is someone else's");
  const facts = { name: file.name, mimeType: file.type, parents: [parent] };
  const answer = fromWorker(await fetch(FILES, { method: "POST", body: file, headers: { "X-Leafen-Facts": encodeURIComponent(JSON.stringify(facts)) } }));
  if (!answer?.ok) throw new Error("the file couldn't be kept on this device");
  return readDriveAnswer(await answer.text()) as DriveFile;
}

/** An editor has the file open while it holds this: it sends what it saves itself (office-web/src/offline.ts). */
const openIn = (id: string) => `leafen-office-${id}`;

async function sendNew(person: string, change: Change): Promise<Sent> {
  return await navigator.locks.request(openIn(change.fileId), { ifAvailable: true }, async (free): Promise<Sent> => (free ? putNew(person, change) : { change, how: "failed" }));
}

async function putNew(person: string, change: Change): Promise<Sent> {
  const held = fromWorker(await fetch(`${FILES}/${encodeURIComponent(change.fileId)}`));
  if (!held?.ok) return { change, how: "failed" };
  const file = new File([await held.blob()], change.facts.name, { type: change.facts.mimeType });
  const put = (parent: string) => upload(person, file, parent, () => undefined, new AbortController().signal);
  const folder = change.facts.parents?.[0] ?? "root";
  // Its folder may have gone, or been closed to them, meanwhile: then it is in My Drive. Only the drive says so: not reached, it waits for its folder.
  const shut = (error: unknown) => folder !== "root" && error instanceof ApiError && (error.status === 404 || error.status === 403);
  const made = await put(folder).catch((error: unknown) => (shut(error) ? put("root") : Promise.reject(error)));
  // Where it is still open, its page goes on with the file it became.
  new BroadcastChannel("leafen-drive-offline").postMessage({ local: change.fileId, id: made.id });
  await fetch(`${CHANGES}/${encodeURIComponent(change.fileId)}`, { method: "DELETE", headers: { "X-Leafen-Owner": person, "X-Leafen-Saved": change.savedTime } });
  return { change, how: "saved" };
}

async function sendChanged(change: Change): Promise<Sent> {
  const said = await askOffice({ id: change.fileId, mimeType: change.facts.mimeType }, "send", SEND_WAIT);
  return { change, how: said?.how ?? "failed" };
}

/** Sends what waits here of a person, as them, telling of each; answers how many still wait. */
export async function sendChanges(person: string, told: (sent: Sent) => void): Promise<number> {
  const changes = await changesHere();
  if (!changes.length) return 0;
  // Only with the server there: what it answers is asked first.
  if (!(await api.about().then(() => true, () => false))) return changes.length;
  for (const change of changes) {
    if (person !== personNow()) break;
    const sent = await (madeHere(change.fileId) ? sendNew(person, change) : sendChanged(change)).catch((error: unknown): Sent => ({ change, how: "failed", why: saidOf(error) }));
    told(sent);
  }
  return (await changesHere()).length;
}
