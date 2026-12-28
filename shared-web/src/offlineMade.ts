// A new file — the editors' blank one, or a template's — where the drive
// can't be reached: on a device the person turned offline on it is made here,
// at the drive's worker's addresses (leafen-drive/drive-web/public/sw.js), opened and
// written in as any file kept here, and put in the drive once it answers — by
// the drive's page (leafen-drive/drive-web/src/offline/changes.ts), the editor that has it
// open, or any page of the office's (leafen-office/office-web/src/offline.ts).
//
// It has its drive ID from the start: "local-" before it here, by itself
// there. However often it is sent — its answer lost with the line, the
// browser gone between the file's getting there and its going from here — the
// drive makes it once, and refuses the ID the next time.
import { loadSession } from "./authSessionStore";
import { browserSha256, randomBytes, randomUUID } from "./browserCrypto";
import { readShowingFileNames } from "./fileNames";
import { officeReadingOf } from "./officeReading";
import { madeHere, readList, type KeptFacts, type KeptList } from "./offlineKept";
import { fetchSignedIn } from "./signedInRequests";
import { madeWith } from "./workbookLocale";

const DEVICE = "/drive/offline/v1/";
const fileAt = (id: string) => `${DEVICE}files/${encodeURIComponent(id)}`;

/** An ID for a new file, of the form the drive gives (files.generateIds). */
export function newId(): string {
  return btoa(String.fromCharCode(...randomBytes(24))).replace(/\+/gu, "-").replace(/\//gu, "_");
}

/** The ID a file made here has in the drive, once it is there. */
export const driveIdOf = (local: string): string => local.replace(/^local-/u, "");

/** Whether a request failed as the drive couldn't be reached, which is no answer of its own. */
export function unreached(error: unknown): boolean {
  const { status, reason } = (error ?? {}) as { status?: number; reason?: string };
  return error instanceof TypeError || (status === 0 && reason !== "aborted") || status === 502 || status === 504;
}

/** What the worker answered, or null without one: an address it has is the server's page then. */
async function fromWorker(address: string, init?: RequestInit): Promise<Response | null> {
  const response = await fetch(address, init).catch(() => null);
  return response?.headers.has("X-Leafen-Device") ? response : null;
}

/** Whether what this device keeps is the person's. */
const keepsFor = async (person: string): Promise<boolean> => Boolean(person) && (await readList())?.owner === person;

/** Whether a new file of a type can be made here without the server, its editor and blank file being here (offlineMaking.ts). */
export function makesHere(list: Pick<KeptList, "making"> | null, mimeType: string): boolean {
  const kind = officeReadingOf("", mimeType)?.kind;
  return Boolean(kind && list?.making?.kinds.includes(kind));
}

export type New = {
  person: string; file: File; parent: string;
  /** The editors' blank file: left as it was made it is no one's work, and doesn't go to the drive. */
  blank: boolean;
  /** The drive is known not to answer: what the file is made of was already this device's own copy. */
  away: boolean;
};

/**
 * Makes a new file: in the drive, by `put` with the ID it is to have, or here where the drive can't be reached and this
 * device keeps the person's files. One whose answer was lost on the way is made here by the same ID, and stays one file.
 */
export async function makeNew<Made>({ person, file, parent, blank, away }: New, put: (id: string) => Promise<Made>): Promise<Made | KeptFacts> {
  const id = newId();
  const here = async () => (await keepsFor(person)) && makesHere(await readList(), file.type);
  if (!away) {
    try {
      return await put(id);
    } catch (error) {
      if (!unreached(error) || !(await here())) throw error;
    }
  }
  if (!(await here())) throw new TypeError("network: this device has no editor for a file made here");
  const me = loadSession()?.user;
  // The person's own, as the drive says of one: the screens draw its row by it.
  const owner = { kind: "drive#user", displayName: me?.name || me?.email || "", emailAddress: me?.email ?? "", me: true };
  const facts = { id: `local-${id}`, name: file.name, mimeType: file.type, parents: [parent], owners: [owner], lastModifyingUser: owner, appProperties: madeWith(file.type) };
  const headers = { "X-Leafen-Facts": encodeURIComponent(JSON.stringify(facts)), ...(blank ? { "X-Leafen-Blank": "1" } : {}) };
  const answer = await fromWorker(`${DEVICE}files`, { method: "POST", body: file, headers });
  if (!answer?.ok) throw new Error("the file couldn't be kept on this device");
  return readShowingFileNames(await answer.text(), (one) => typeof one.mimeType === "string", ["name"]) as KeptFacts;
}

/** A file made here that waits to go to the drive: its content as it is now, and the folder it was made for. */
export type Waiting = { person: string; local: string; bytes: Uint8Array; facts: { parents?: string[] } & object };

/** Where a file made here got to: its ID there, whether in My Drive as its folder takes nothing of the person's any more, and `over`. */
export type Arrived = {
  id: string; rooted: boolean;
  /** The version that got there before, its going from here cut off, where more was written since: that waits on as a change over it. */
  over?: string;
};

/** The first version of a file the drive has by the ID already, where it is the person's own; null where it isn't, or is none of theirs to see. */
async function sentBefore(id: string): Promise<{ id: string; size?: string; sha256Checksum?: string } | null> {
  const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}/revisions?pageSize=1&fields=revisions(id,size,sha256Checksum,lastModifyingUser(me))`);
  if (response.status === 403 || response.status === 404) return null;
  const said = response.ok ? ((await response.json().catch(() => null)) as { revisions?: { id: string; size?: string; sha256Checksum?: string; lastModifyingUser?: { me?: boolean } }[] } | null) : null;
  if (!said?.revisions) throw new TypeError("network: the drive couldn't say what it has by the ID");
  const first = said.revisions[0];
  return first?.lastModifyingUser?.me ? first : null;
}

/**
 * Puts a file made here in the drive with `put`, once: in the folder it was made for, or in My Drive where that has
 * gone, or was closed to the person, meanwhile. Only the drive says so: not reached, the file waits for its folder. One
 * the drive has by its ID already is the one that got there before, where it is the person's and as it was sent; what
 * was written in it since stays here as a change of that file. Anyone else's by the ID, the file goes by another.
 */
export async function sendMade({ person, local, bytes, facts }: Waiting, put: (parent: string, id: string) => Promise<unknown>): Promise<Arrived> {
  const folder = facts.parents?.[0] ?? "root";
  const into = async (parent: string, id: string): Promise<Arrived> => {
    const rooted = parent !== folder;
    try {
      await put(parent, id);
      return { id, rooted };
    } catch (error) {
      if ((error as { reason?: string }).reason !== "duplicate") throw error;
    }
    const before = await sentBefore(id);
    if (!before) return into(parent, newId());
    if (Number(before.size) === bytes.byteLength && before.sha256Checksum === (await browserSha256(bytes))) return { id, rooted };
    await goesOnAs(person, id, before.id, bytes, facts);
    return { id, rooted, over: before.id };
  };
  const shut = (error: unknown) => folder !== "root" && [403, 404].includes((error as { status?: number }).status ?? 0);
  return into(folder, driveIdOf(local)).catch((error: unknown) => (shut(error) ? into("root", driveIdOf(local)) : Promise.reject(error)));
}

/** Keeps what was written in a file made here as a change of the file it is in the drive, over the version that got there. */
async function goesOnAs(person: string, id: string, over: string, bytes: Uint8Array, facts: object): Promise<void> {
  if (!(await keepsFor(person))) throw new Error("what is kept on this device is someone else's");
  // Named, so that the drive knows it again where its answer is lost (office-web saveNames.ts).
  const headers = { "X-Leafen-Over": over, "X-Leafen-Save": randomUUID(), "X-Leafen-Facts": encodeURIComponent(JSON.stringify({ ...facts, id })) };
  const kept = await fromWorker(fileAt(id), { method: "PUT", headers, body: new Blob([bytes as BlobPart]) });
  if (!kept?.ok) throw new Error("the file couldn't be kept on this device");
}

/**
 * The address of the file one made here became, for a page opened at its address from before — a tab the browser opened
 * again, one the Leafen app did —; null where it still waits here, or is no file made here.
 */
export async function becameAddress(fileId: string, address: string): Promise<string | null> {
  if (!madeHere(fileId) || (await fromWorker(fileAt(fileId)))?.ok) return null;
  return address.replace(encodeURIComponent(fileId), encodeURIComponent(driveIdOf(fileId)));
}
