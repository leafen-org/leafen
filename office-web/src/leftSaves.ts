// An editor's save is kept on this device from before it is sent until the drive has it, whatever it fails by — the
// drive can't be reached, has no room, refuses it, the sign-in ended — and however its page is left: by the person, by
// the Leafen app that ends, with the computer. One the browser keeps going past its page (wopi.ts: keepalive, 64 KiB in
// all) is sent at once, and may get there so; a larger one is cut by its page's going, unless the page's worker carries
// it on (web/public/sw-saves.js). Kept, it goes to the
// drive from the person's next office page here: one already open, as soon as the page that kept it is gone; or the
// file's own as it opens, before the file is read, so that it opens with it — or, where it can't go yet, opens with it as
// it is kept, unsaved as it was left (withLeft). It goes as the file's next version where
// the drive still has the version it was made over; where someone else saved another meanwhile, in a copy beside the
// file, as what is changed in an editor does when another version comes in; where the person may no longer change the
// file, in a copy of their own. One that got there anyway — its page's worker carried it, or it went as its page did —
// is only let go of. Kept for the person who made it (shared-web writtenHere.ts): counted, and asked about, before
// they sign out, and gone with a sign-out by hand.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { browserSha256, randomUUID } from "@leafen/shared-web/browserCrypto";
import { sendsWhatWaits } from "@leafen/shared-web/serverMoved";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { changeWrittenEntries, readWrittenEntry, writtenEntries } from "@leafen/shared-web/writtenHere";
import { uploadFile } from "./api";
import type { FileResource } from "./filesWire.generated";
import { copyName } from "./copyName";
import { enteredOver } from "./enteredCells";
import { renewEvery } from "./hold";
import { lockGone, openHere, whereFree } from "./lockName";
import { takenAlong } from "./keptBeside";
import { opensWhatWaits } from "./leftOpened";
import { keepApart, sayKeptApart } from "./reopen";
import { officeJson } from "./shownNames";
import { keepInCopy, type Copied } from "./unsentCopies";
import { signedInAs } from "./whose";
import { host, LockedElsewhere, nameOf, NewerVersion, NotOpened, openForEditing, type KeepWhileSent, type Opened, type Unsent } from "./wopi";

type Host = ReturnType<typeof host>;

/** Each file's save kept, by its ID, under the person. */
const NAME = "leafen-office-unsent-saves";
/**
 * A save kept: by the name it was sent by, under the lock it was made in, with the file's name as it was known, and
 * `by` who opened the file it was changed in. One an earlier version kept says none: it went under whoever was signed
 * in as it was kept, who may be another than wrote it, and is only taken out by a press (EarlierUnsent.tsx).
 */
type Left = Unsent & { save: string; lock: string; name: string; by?: string };
/** Where one of an earlier version is kept on, its file's own place taken by what is kept now. */
const earlierAs = (fileId: string, save: string) => `earlier:${fileId}:${save}`;
const fileOfEntry = (entry: string) => /^earlier:(.+):[^:]+$/u.exec(entry)?.[1] ?? entry;

/** One page of this browser at a time has a file's save on its way or sends one: the next waits till it is done, or its page gone. */
const inTurn = <T>(fileId: string, work: () => Promise<T>): Promise<T> =>
  typeof navigator.locks === "undefined" ? work() : (navigator.locks.request(`leafen-office-left-save:${fileId}`, work) as Promise<T>);
/** Where a page tells the person's other pages here that it keeps a save while it goes. */
const told = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel("leafen-office-left-saves");
const person = () => loadSession()?.user.id ?? "";

const types: Record<string, string> = {
  docx: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
  xlsx: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
  pptx: "application/vnd.openxmlformats-officedocument.presentationml.presentation",
  hwp: "application/x-hwp",
  hwpx: "application/hwp+zip",
};
const typeOf = (name: string) => types[/\.([a-z0-9]+)$/iu.exec(name)?.[1]?.toLowerCase() ?? ""] ?? "";

/** Each file's turn this page has, from its first save the drive hasn't to the last it has: the next page waits till then, or till this one is gone. */
const turns = new Map<string, () => void>();
const takeTurn = (fileId: string) => new Promise<void>((taken) => {
  if (turns.has(fileId)) return taken();
  turns.set(fileId, () => undefined);
  void inTurn(fileId, () => new Promise<void>((end) => {
    turns.set(fileId, end);
    taken();
  }));
  // One that another page sends something of just now is kept all the same.
  window.setTimeout(taken, 1_000);
});
const endTurn = (fileId: string) => {
  turns.get(fileId)?.();
  turns.delete(fileId);
};
/** The files whose last save this device couldn't keep. */
const notKept = new Set<string>();
let times = 0;
/** How many times an editor's content was kept here. */
export const keeps = (): number => times;
/** Whether what an editor here couldn't save is on this device, to go from here later. */
export const keptHere = (): boolean => !notKept.size;

/** Keeps what the person's editor has of a file on this device, where no save of it can go now: whether it is kept. */
export async function keepHere(user: string, fileId: string, lock: string, { bytes, over, byItself, locale }: Unsent, save = randomUUID()): Promise<boolean> {
  if (!user || !fileId) return false;
  // Its own bytes, not a view of more: a view would keep all the buffer it is of.
  const own = bytes.byteLength === bytes.buffer.byteLength ? bytes : bytes.slice();
  await takeTurn(fileId);
  // Of what is kept here, this file's alone is read and written (writtenHere.ts).
  const kept = await changeWrittenEntries<Left>(NAME, user, [fileId], (all) => {
    const before = all[fileId];
    if (before && !before.by) all[earlierAs(fileId, before.save)] = before;
    all[fileId] = { bytes: own, over, byItself, locale, save, lock, name: nameOf(fileId), by: user };
  });
  if (!kept) return notKept.add(fileId), false;
  times += 1;
  notKept.delete(fileId);
  told?.postMessage({ user, fileId });
  return true;
}

/** Keeps the person's saves on the device until the drive has them (wopi.ts `save` with `keep`): theirs, whoever is signed in by then (whose.ts). */
export const keepWhileSent = (user: string): KeepWhileSent => async (fileId, lock, unsent, send, goesOn) => {
  const save = randomUUID();
  const sent = goesOn ? send(save) : null;
  void sent?.catch(() => undefined);
  await keepHere(user, fileId, lock, unsent, save);
  const response = await (sent ?? send(save));
  if (response.ok) await letGoHere(user, fileId, save);
  return response;
};

/** The drive has what was kept of the person's of a file, as its next version or in a copy: nothing of it waits here — of the save by that name, where one is given. */
export async function letGoHere(user: string, fileId: string, save?: string): Promise<void> {
  await letGo(user, fileId, save);
  notKept.delete(fileId);
  endTurn(fileId);
}

const letGo = (user: string, fileId: string, save?: string) => changeWrittenEntries<Left>(NAME, user, [fileId], (all) => {
  if (all[fileId]?.by && (!save || all[fileId].save === save)) delete all[fileId];
});

/** What an earlier version kept of a file here, whoever wrote it: said to be there, its words shown to no one. */
export type Earlier = { save: string; name: string; type: string };
/**
 * Those of the files the person can open, by the names the drive has for them: of one they can't nothing is said, and it
 * stays, as one does that the drive can't be asked about now. One whose words the file has already — the save got there,
 * its page gone before it heard — is let go of.
 */
export async function earlierLeft(user: string): Promise<Earlier[]> {
  const found: Earlier[] = [];
  for (const [entry, left] of await earlierKept(user)) {
    const fileId = fileOfEntry(entry);
    const response = signedInAs(user)
      ? await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=name,mimeType`).catch(() => null) : null;
    if (!response?.ok || !signedInAs(user)) continue;
    const { name, mimeType } = (await officeJson(response).catch(() => ({}))) as Partial<Pick<FileResource, "name" | "mimeType">>;
    if (!name) continue;
    if (await inDrive(fileId, left.bytes)) await letGoEarlier(user, entry, left.save);
    else found.push({ save: left.save, name, type: mimeType ?? typeOf(name) });
  }
  return found;
}
/** An earlier version's, by its own name, not by where it is: it gives its file's place to what is kept now. */
const isEarlier = (left: Left | undefined, save: string) => Boolean(left?.bytes) && !left?.by && left?.save === save;
const letGoEarlier = (user: string, entry: string, save: string) => changeWrittenEntries<Left>(NAME, user, [entry], (all) => {
  if (isEarlier(all[entry], save)) delete all[entry];
});
/** What earlier versions kept here, by where each is: read one at a time, as one may be large. */
async function earlierKept(user: string): Promise<[string, Left][]> {
  const found: [string, Left][] = [];
  for (const entry of await writtenEntries(NAME, user)) {
    const left = await readWrittenEntry<Left>(NAME, user, entry);
    if (left?.bytes && !left.by) found.push([entry, left]);
  }
  return found;
}

/** Takes it out, as the person asked: a copy in their own drive, and it is let go of here once that is made. */
export async function takeEarlier(user: string, { save, name, type }: Earlier): Promise<Copied | null> {
  const [entry, left] = (await earlierKept(user)).find(([, one]) => isEarlier(one, save)) ?? [];
  if (!entry || !left || !signedInAs(user)) return null;
  const made = await uploadFile(new File([left.bytes as BlobPart], copyName(name), { type }), undefined, await takenAlong(fileOfEntry(entry)));
  await letGoEarlier(user, entry, save);
  return { id: made.id, name: made.name };
}

/** The editor of a file here is done with it: what it has left goes from the next page that looks. */
export const leaveHere = endTurn;

/**
 * What the person's own page left of a file here, to be shown while it goes to the drive (firstLook.ts): read, and nothing
 * done with it. None of what was kept as another's, or by an earlier version, which can't say whose it is, however the
 * accounts here are named. (Its sending holds the file's name among the editors here meanwhile, as an open one does.)
 */
export async function leftHere(user: string, fileId: string): Promise<Uint8Array | null> {
  if (!signedInAs(user)) return null;
  const left = await readWrittenEntry<Left>(NAME, user, fileId);
  return left?.bytes && left.by === user && signedInAs(user) ? left.bytes : null;
}

/**
 * The file as its editor opens it: with what was left of it here where that couldn't go to the drive yet (sendLeftSave),
 * to be edited on and saved as it was; else as the drive has it. Not where someone else edits it now, nor in another tab.
 */
export async function withLeft(fileId: string, opened: Opened, file: Host): Promise<Host> {
  if (!opened.canWrite || (opened.editing && !opened.editing.me)) return file;
  const left = await readWrittenEntry<Left>(NAME, person(), fileId);
  if (!left?.bytes || !left.by || (await openHere(fileId))) return file;
  return { ...file, content: async () => ({ version: left.over, bytes: left.bytes, changed: true, locale: left.locale }) };
}

export const same = (one: Uint8Array, other: Uint8Array): boolean => one.length === other.length && one.every((byte, at) => byte === other[at]);

/** The file's newest version as the drive gives it; null where it can't be had, or isn't as long as `size`, asked first. */
async function newest(fileId: string, size: number): Promise<Uint8Array | null> {
  const at = `/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true`;
  const facts = await fetchSignedIn(`${at}&fields=size`).catch(() => null);
  const long = facts?.ok ? ((await facts.json().catch(() => null)) as { size?: string } | null)?.size : undefined;
  if (Number(long) !== size) return null;
  const response = await fetchSignedIn(`${at}&alt=media`).catch(() => null);
  const taken = response?.ok ? await response.arrayBuffer().catch(() => null) : null;
  return taken && new Uint8Array(taken);
}

/**
 * Whether the file's newest version in the drive is these bytes: by its checksum, where this browser makes one, else —
 * at a plain http address, or of a file with none — by its content; false where neither can be told.
 */
async function inDrive(fileId: string, bytes: Uint8Array, file?: Host): Promise<boolean> {
  const digest = await browserSha256(bytes);
  if (digest) {
    const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=sha256Checksum`).catch(() => null);
    const sum = response?.ok ? ((await response.json().catch(() => null)) as { sha256Checksum?: string } | null)?.sha256Checksum : undefined;
    if (sum) return sum === digest;
  }
  const now = file ? (await file.content().catch(() => null))?.bytes : await newest(fileId, bytes.length);
  return Boolean(now && same(now, bytes));
}

/**
 * Waits while the worker of this page still carries a save of that name on to the drive (web/public/sw-saves.js): it
 * is sent again only where it didn't get there. A worker of an earlier version answers nothing, and carries none so.
 */
function carriedOn(save: string): Promise<void> {
  const worker = navigator.serviceWorker?.controller;
  if (!worker) return Promise.resolve();
  return new Promise((done) => {
    const { port1, port2 } = new MessageChannel();
    let wait = window.setTimeout(done, 2_000);
    port1.onmessage = ({ data }: MessageEvent<{ carried?: boolean; done?: boolean }>) => {
      window.clearTimeout(wait);
      // Carried: told once it is done, and given up waiting for as the drive gives up on a save on its way (turns.go).
      if (data?.carried) return void (wait = window.setTimeout(done, 6 * 60_000));
      port1.close();
      done();
    };
    worker.postMessage({ type: "leafen-office-save-carried", name: save }, [port2]);
  });
}

/**
 * Sends the file's save kept here, where no editor in this browser has the file: in its turn, once the page that kept
 * it is gone. `opening` where the file is opening on this page, which then says if it went in a copy.
 */
async function sendLeft(user: string, fileId: string, opening: boolean): Promise<void> {
  const left = await readWrittenEntry<Left>(NAME, user, fileId);
  if (!left?.bytes || typeof left.save !== "string" || left.by !== user) return;
  await carriedOn(left.save);
  if (!signedInAs(user)) return;
  await whereFree(fileId, async () => {
    const done = () => letGo(user, fileId, left.save);
    if (await inDrive(fileId, left.bytes)) return done();
    const opened = await openForEditing(fileId).catch((error: unknown) => {
      if (error instanceof NotOpened && (error.status === 403 || error.status === 404)) return null;
      throw error;
    });
    if (!signedInAs(user)) return;
    const name = left.name || fileId;
    // Out of the person's reach now: what they changed is in a copy of their own, or waits for one (unsentCopies.ts).
    const inOwn = async () => {
      if ((await keepInCopy(user, fileId, left.bytes, name, typeOf(name), left.locale)) !== "lost") await done();
    };
    if (!opened) return inOwn();
    const file = host(opened);
    const apart = async () => {
      const copied = await keepApart(file, left.bytes, name, typeOf(name), user, left.locale).catch(() => "");
      if (!copied) return inOwn();
      if (opening) sayKeptApart(fileId);
      await done();
    };
    if (!opened.canWrite) return apart();
    // Someone edits it now: it waits for them, as two would write over each other.
    if (!(await file.lock(left.lock))) return;
    // Kept while it goes, as an open editor keeps it: a large file on a slow line takes minutes.
    const keep = window.setInterval(() => void file.refresh(left.lock).catch(() => null), renewEvery);
    try {
      const { version } = await file.save(left.lock, left.bytes, { from: { version: left.over, bytes: left.bytes, changed: true }, byItself: left.byItself, locale: left.locale });
      await enteredOver(user, fileId, left.over, version);
      await done();
    } catch (error) {
      if (error instanceof NewerVersion) return (await inDrive(fileId, left.bytes, file)) ? done() : apart();
      if (!(error instanceof LockedElsewhere)) throw error;
    } finally {
      window.clearInterval(keep);
      // Let go of before the file opens here, which takes its own lock.
      if ((await file.unlock(left.lock).catch(() => null))?.ok) lockGone(fileId, left.lock);
    }
  });
}

/** Sends what a page of the file left on this device before the file opens here, so that it opens with it. */
export async function sendLeftSave(fileId: string): Promise<void> {
  const user = person();
  if (!user || !(await writtenEntries(NAME, user)).includes(fileId)) return;
  const sent = inTurn(fileId, () => sendLeft(user, fileId, true)).catch(() => undefined);
  // Another tab that has the file open sends its own: one on its way is waited for, one that can't go isn't.
  await ((await openHere(fileId)) ? Promise.race([sent, new Promise((done) => window.setTimeout(done, 5_000))]) : sent);
}

/**
 * Sends the saves the person's pages left on this device: now, as another page here keeps one (once that page is gone,
 * where it didn't send it), and as the network comes back — but the file this page opens (`opening`), whose opening
 * sends its own. Where a browser can't tell when a page is gone, only a file's opening sends it. Answers how to stop.
 */
export function sendLeftSaves(user: string, opening = ""): () => void {
  if (typeof navigator.locks === "undefined") return () => undefined;
  const asked = new Set<string>();
  const send = (fileId: string) => {
    if (fileId === opening || asked.has(fileId)) return;
    asked.add(fileId);
    void inTurn(fileId, () => sendLeft(user, fileId, false)).catch(() => undefined).finally(() => asked.delete(fileId));
  };
  const all = () => void writtenEntries(NAME, user).then((left) => left.forEach(send), () => undefined);
  const heard = ({ data }: MessageEvent<{ user?: string; fileId?: string }>) => {
    if (data?.user === user && data.fileId) send(data.fileId);
  };
  all();
  told?.addEventListener("message", heard);
  window.addEventListener("online", all);
  // What only a file's opening sends is sent so too then, behind what else goes.
  const moved = sendsWhatWaits(async () => {
    all();
    void opensWhatWaits(user, opening).catch(() => undefined);
  });
  return () => {
    moved();
    told?.removeEventListener("message", heard);
    window.removeEventListener("online", all);
  };
}
