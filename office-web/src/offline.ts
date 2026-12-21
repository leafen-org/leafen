// Files opened, changed and sent where the server can't be reached, on a
// device the person turned offline on (the drive's settings): the files are
// at addresses the drive's worker answers (drive-web/public/sw.js says
// them), and an editor reaches one there as it reaches the drive (the same
// operations as wopi.ts host). What is saved meanwhile stays on the device
// with the version it was changed over, and goes to the drive once it
// answers: as the file's next version where that is still its newest, and
// in a copy where someone else saved another, or the person may no longer
// change the file.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { uploadFile } from "./api";
import { lockGone, whereFree } from "./lockName";
import { keepApart } from "./reopen";
import { renewEvery, type Held } from "./hold";
import { keepHere as keepLeft, keepWhileSent, leaveHere, letGoHere, sendLeftSave, withLeft } from "./leftSaves";
import { signedInAs } from "./whose";
import { host, LockedElsewhere, NewerVersion, NotOpened, openForEditing, Unreached, type Content, type DriveFacts, type Opened } from "./wopi";

type File = ReturnType<typeof host>;

const DEVICE = "/drive/offline/v1/";
/** The cache the files are in. */
const FILES = "leafen-drive-offline-files";
const fileAt = (id: string) => `${DEVICE}files/${encodeURIComponent(id)}`;
const changeAt = (id: string) => `${DEVICE}changes/${encodeURIComponent(id)}`;
/** A file made on this device that the drive doesn't have yet. */
const madeHere = (id: string) => id.startsWith("local-");
/** Where the drive's page says which file one made here became, and the turn it takes to send them (its src/offline/). */
const channel = "leafen-drive-offline";
/** How long between two tries to reach the drive again. */
const tryEvery = 10_000;

/** What the drive's worker answers; null where there is none, and the address is the server's. */
async function fromWorker(address: string, init?: RequestInit): Promise<Response | null> {
  if (!navigator.serviceWorker?.controller) return null;
  const response = await fetch(address, init).catch(() => null);
  return response?.headers.has("X-Leafen-Device") ? response : null;
}

type Here = { bytes: Uint8Array; over: string; changed: boolean; facts: DriveFacts & { name?: string } };

/** What this device keeps to open without the server: one person's files, and whose. */
async function listed(): Promise<{ owner?: string; files?: { id: string }[] } | null> {
  const list = await caches.match(`${DEVICE}list`, { cacheName: FILES }).catch(() => undefined);
  return (await list?.json().catch(() => null)) ?? null;
}
const keptFor = async (user: string) => Boolean(user) && (await listed())?.owner === user;
/** Who is signed in as a file opens, or is sent: what this device has of another's isn't theirs (whose.ts). */
const person = () => loadSession()?.user.id ?? "";

/**
 * What the person changed in the file here, where it waits: it is theirs still where the worker answers for none of it,
 * as the list is gone, or someone else's, another having signed in here since, or the page has no worker.
 */
async function waitingOf(fileId: string, user: string): Promise<{ key: Request; change: Response } | null> {
  if (!user || !("caches" in window) || !(await caches.has(FILES))) return null;
  const cache = await caches.open(FILES);
  for (const key of await cache.keys(changeAt(fileId), { ignoreSearch: true, ignoreVary: true })) {
    const change = await cache.match(key, { ignoreVary: true });
    if (change?.headers.get("X-Leafen-Owner") === user) return { key, change };
  }
  return null;
}

/** The file as this device has it for the person, or null. */
async function hereOf(fileId: string, user: string): Promise<Here | null> {
  const kept = (await keptFor(user)) ? await fromWorker(fileAt(fileId)) : null;
  const response = kept?.ok ? kept : (await waitingOf(fileId, user))?.change;
  if (!response) return null;
  return {
    bytes: new Uint8Array(await response.arrayBuffer()), over: response.headers.get("X-Leafen-Over") ?? "",
    changed: response !== kept || response.headers.has("X-Leafen-Changed"),
    facts: JSON.parse(decodeURIComponent(response.headers.get("X-Leafen-Facts") ?? "%7B%7D")) as Here["facts"],
  };
}

/** Keeps content the person changed over a version of the file on this device: whether it could. */
async function keepHere(fileId: string, bytes: Uint8Array, over: string, user: string): Promise<boolean> {
  if (!(await keptFor(user))) return false;
  const response = await fromWorker(fileAt(fileId), { method: "PUT", headers: { "X-Leafen-Over": over }, body: new Blob([bytes as BlobPart]) });
  return response?.ok ?? false;
}

/** What the person changed here is in the drive: as this version of the file, or in a copy, which leaves the file as it was. Someone else's of the file waits on. */
async function inDrive(fileId: string, user: string, version?: string): Promise<void> {
  const headers = { "X-Leafen-Owner": user, ...(version ? { "X-Leafen-Version": version } : {}) };
  if ((await fromWorker(changeAt(fileId), { method: "DELETE", headers }))?.ok) return;
  const waiting = await waitingOf(fileId, user);
  if (waiting) await (await caches.open(FILES)).delete(waiting.key, { ignoreVary: true });
}

/** Whether this device keeps the file, to open it without the server. */
async function isKept(fileId: string): Promise<boolean> {
  return (await listed())?.files?.some((file) => file.id === fileId) ?? false;
}

/** Keeps on this device what the drive has now, so that the server gone the next moment the file opens here as it was left. */
async function keepNewest(fileId: string, { version, bytes }: Content, user: string): Promise<void> {
  if (version && (await isKept(fileId)) && (await keepHere(fileId, bytes, version, user))) await inDrive(fileId, user, version);
}

const notHere = () => Promise.reject(new Unreached());

/** The host's operations on the file as this device has it. */
function deviceHost(fileId: string, here: Here): File {
  const { facts, over } = here;
  // Nothing is let go of, or held, where no one is told.
  const untold = () => Promise.resolve(new Response(null, { status: 503 }));
  return {
    info: async () => ({ BaseFileName: facts.name ?? fileId, UserFriendlyName: "", UserCanWrite: facts.capabilities?.canEdit !== false, Version: over, HostEditUrl: "" }),
    content: async () => ({ version: over, bytes: here.bytes, changed: here.changed }),
    lock: async () => true,
    refresh: untold,
    unlock: untold,
    letGo: async () => false,
    save: notHere,
    restoreVersion: notHere,
    saveCopy: notHere,
  };
}

export type Reached = { opened: Opened; file: File; here: boolean };

/**
 * Opens a file to edit: from the drive, or as this device has it where the
 * drive can't be reached. What was changed in it here and isn't in the drive
 * yet goes there first, and so does a save a page of it left (leftSaves.ts).
 */
export async function openFile(fileId: string): Promise<Reached> {
  const changed = madeHere(fileId) ? null : await hereOf(fileId, person()).catch(() => null);
  if (changed?.changed) await sendHere(fileId, changed).catch(() => "failed");
  if (!madeHere(fileId)) await sendLeftSave(fileId);
  try {
    const opened = await openForEditing(fileId);
    return { opened, file: await withLeft(fileId, opened, host(opened)), here: false };
  } catch (error) {
    if (!(error instanceof Unreached) && !madeHere(fileId)) throw error;
    const here = await hereOf(fileId, person());
    if (!here) throw error;
    return { opened: { wopiSrc: "", accessToken: "", canWrite: here.facts.capabilities?.canEdit !== false, editing: null }, file: deviceHost(fileId, here), here: true };
  }
}

export type Sent = "saved" | "copied" | "failed";

/** Sends what was changed in a file on this device to the drive, where no editor has it open here. */
export async function sendHere(fileId: string, known?: Here): Promise<Sent> {
  const user = person();
  const here = known ?? (await hereOf(fileId, user));
  if (!here?.changed) return here ? "saved" : "failed";
  const send = async (lock: string): Promise<Sent> => {
    const name = here.facts.name ?? fileId;
    const apart = async (file: File): Promise<Sent> => {
      await keepApart(file, here.bytes, name, here.facts.mimeType, user);
      await inDrive(fileId, user);
      return "copied";
    };
    const opened = await openForEditing(fileId).catch((error: unknown) => {
      if (error instanceof NotOpened && (error.status === 403 || error.status === 404)) return null;
      throw error;
    });
    if (!signedInAs(user)) return "failed";
    if (!opened) return apart(deviceHost(fileId, here));
    const file = host(opened);
    if (!opened.canWrite) return apart(file);
    // Someone edits it now: it waits for them, as two would write over each other.
    if (!(await file.lock(lock))) return "failed";
    // Kept while it goes, as an open editor keeps it: a large file on a slow line takes minutes.
    const keep = window.setInterval(() => void file.refresh(lock).catch(() => null), renewEvery);
    try {
      const { version } = await file.save(lock, here.bytes, { from: { version: here.over, bytes: here.bytes, changed: true } });
      await inDrive(fileId, user, version);
      return "saved";
    } catch (error) {
      if (error instanceof NewerVersion) return apart(file);
      if (error instanceof LockedElsewhere) return "failed";
      throw error;
    } finally {
      window.clearInterval(keep);
      void file.unlock(lock).then((gone) => gone.ok && lockGone(fileId, lock), () => undefined);
    }
  };
  return (await whereFree(fileId, send)) ?? "failed";
}

export type Reach = {
  /** Writes the file to the drive, or on this device while the drive can't be reached. */
  save: (bytes: Uint8Array, options: { from: Content | null; byItself?: boolean }) => Promise<Content>;
  /** Keeps on this device what was changed while no save gets through, until the next is tried (leftSaves.ts): whether it is. */
  keep: (bytes: Uint8Array, options: { from: Content | null; byItself: boolean }) => Promise<boolean>;
  /** Whether the person may no longer change the file, so that what was changed goes to one of their own. */
  apart: () => boolean;
  /** What was changed is in a copy now: nothing of it waits on this device. */
  copied: () => Promise<void>;
  stop: () => void;
};

/**
 * How an open editor's saves reach the file. `away` is told when they go to
 * the device and when the drive is had again; `again` has the editor save
 * once more, what it has being only here; `changed` opens the file again
 * where nothing was changed here but the person may no longer change it;
 * `became` is told the file one made here became in the drive, and its
 * version there.
 */
export function reachFile({ user, fileId, held, lock, here, away, again, changed, became }: {
  /** Who opened the file: what is kept here is theirs (whose.ts). */
  user: string; fileId: () => string; held: Held; lock: string; here: Reached["here"]; away: (now: boolean) => void;
  again: () => void; changed: () => void; became: (id: string, version: string) => void;
}): Reach {
  let off = false;
  let kept = false;
  let apart = false;
  let stopped = false;
  let trying = false;
  let made = "";
  let timer = 0;
  const go = (now: boolean) => {
    off = now;
    away(now);
    window.clearInterval(timer);
    if (now) timer = window.setInterval(() => void back(), tryEvery);
  };
  const back = async () => {
    if (stopped || !off || trying || !signedInAs(user)) return;
    trying = true;
    try {
      if (madeHere(fileId()) && !(await sendNew(fileId()))) return;
      const id = made || fileId();
      const opened = await openForEditing(id);
      if (stopped) return;
      held.switchTo(host(opened), opened);
      apart = !opened.canWrite;
      if (id !== fileId()) became(id, (await held.file().info()).Version);
    } catch (error) {
      // Their sign-in ended while the drive was away: they sign in again first.
      if (error instanceof NotOpened && error.status === 401) void held.readmit();
      // An answer that it isn't there for them any more is the drive's too.
      if (!(error instanceof NotOpened) || (error.status !== 403 && error.status !== 404)) return;
      apart = true;
    } finally {
      trying = false;
    }
    go(false);
    if (kept) return again();
    if (apart) return changed();
    void held.retake();
  };
  const online = () => void back();
  window.addEventListener("online", online);
  // The drive's page may have sent a file made here before this one does.
  const heard = new BroadcastChannel(channel);
  heard.onmessage = ({ data }: MessageEvent<{ local?: string; id?: string }>) => {
    if (data?.local !== fileId() || !data.id) return;
    made = data.id;
    void back();
  };
  /** Puts a file made here in the drive, in its turn: whether it is there now. */
  const sendNew = async (local: string) => {
    if (made) return true;
    await navigator.locks.request(channel, { ifAvailable: true }, async (turn) => {
      const file = turn && !made ? await hereOf(local, user) : null;
      if (!file) return;
      const upload = (parent?: string) => uploadFile(new File([file.bytes as BlobPart], file.facts.name ?? local, { type: file.facts.mimeType }), parent);
      // Its folder may have gone, or been closed to them, meanwhile: then it is in My Drive.
      const sent = await upload(file.facts.parents?.[0]).catch((error: unknown) => (file.facts.parents?.[0] ? upload() : Promise.reject(error)));
      made = sent.id;
      new BroadcastChannel(channel).postMessage({ local, id: made });
      await inDrive(local, user);
    }).catch(() => undefined);
    return made !== "";
  };
  const onDevice = async (bytes: Uint8Array, from: Content | null): Promise<Content | null> => {
    if (!from || (!from.version && !madeHere(fileId())) || !(await keepHere(fileId(), bytes, from.version, user))) return null;
    kept = true;
    return { version: from.version, bytes, changed: true };
  };
  if (here) {
    void hereOf(fileId(), user).then((file) => (kept = kept || Boolean(file?.changed)));
    go(true);
  }
  return {
    async save(bytes, { from, byItself }) {
      if (apart) throw new LockedElsewhere("the person may no longer change the file");
      if (!off) {
        try {
          // Kept on the device until the drive has it (leftSaves.ts).
          const saved = await held.under((at) => at.save(lock, bytes, { from, byItself, keep: keepWhileSent(user) }));
          if (kept) await inDrive(fileId(), user, saved.version);
          else void keepNewest(fileId(), saved, user).catch(() => undefined);
          kept = false;
          return saved;
        } catch (error) {
          if (!(error instanceof Unreached)) throw error;
          const mine = await onDevice(bytes, from);
          if (!mine) throw error;
          go(true);
          await letGoHere(user, fileId());
          return mine;
        }
      }
      const mine = await onDevice(bytes, from);
      if (!mine) throw new Unreached();
      return mine;
    },
    keep: (bytes, { from, byItself }) => keepLeft(user, fileId(), lock, { bytes, over: from?.version ?? "", byItself }),
    apart: () => apart,
    async copied() {
      await letGoHere(user, fileId());
      if (kept) await inDrive(fileId(), user);
      kept = false;
    },
    stop() {
      stopped = true;
      leaveHere(fileId());
      window.clearInterval(timer);
      window.removeEventListener("online", online);
      heard.close();
    },
  };
}

/** Removes what this device keeps of the drive, as its person signs out (shared-web/src/offlineKept.ts does the same for the drive's page). */
export async function forgetHere(): Promise<void> {
  if (!("caches" in window) || !navigator.serviceWorker) return;
  const cache = await caches.open(FILES);
  // The list first: without it the worker, which answers this page until it goes, keeps nothing more.
  await cache.delete(`${DEVICE}list`);
  for (const registration of await navigator.serviceWorker.getRegistrations()) {
    if (["/drive/", "/office/"].includes(new URL(registration.scope).pathname)) await registration.unregister();
  }
  await Promise.all((await caches.keys()).filter((name) => name.startsWith("leafen-drive-offline-") && name !== FILES).map((name) => caches.delete(name)));
  // What was changed here and isn't in the drive yet stays for the one who changed it.
  const keys = await cache.keys();
  const left = keys.filter((key) => new URL(key.url).pathname.startsWith(`${DEVICE}changes/`));
  await Promise.all(keys.filter((key) => !left.includes(key)).map((key) => cache.delete(key)));
  if (!left.length) await caches.delete(FILES);
}
