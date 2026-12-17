// An editor's save too large for a browser to keep going once its page is left (wopi.ts: keepalive, 64 KiB in all) —
// most sheets', decks' and Hangul documents' — is kept on this device as it goes, and let go once it is sent: the drive
// answered it, or the page heard it couldn't (the editor tries it again, or keeps it as it keeps any it couldn't save).
// A page left on the way cuts it, unless the page's worker carries it on (web/public/sw-saves.js). Kept, it goes to the
// drive from the person's next office page here: one already open, as soon as the page that kept it is gone; or the
// file's own as it opens, before the file is read, so that it opens with it. It goes as the file's next version where
// the drive still has the version it was made over; where someone else saved another meanwhile, in a copy beside the
// file, as what is changed in an editor does when another version comes in; where the person may no longer change the
// file, in a copy of their own. One that got there anyway — its page's worker carried it, or it went as its page did —
// is only let go of. Kept for the person who made it (shared-web writtenHere.ts): counted, and asked about, before
// they sign out, and gone with a sign-out by hand.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { changeWritten, readWritten } from "@leafen/shared-web/writtenHere";
import { uploadFile } from "./api";
import { copyName } from "./copyName";
import { renewEvery } from "./hold";
import { newId } from "./ids";
import { lockGone, whereFree } from "./lockName";
import { keepApart, sayKeptApart } from "./reopen";
import { host, LockedElsewhere, nameOf, NewerVersion, NotOpened, openForEditing, type KeepWhileSent, type Larger } from "./wopi";

type Host = ReturnType<typeof host>;

/** Each file's save kept, by its ID, under the person. */
const NAME = "leafen-office-unsent-saves";
/** A save kept: by the name it was sent by, under the lock it was made in, with the file's name as it was known. */
type Left = Larger & { save: string; lock: string; name: string };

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

/** Keeps a larger save on the device while it goes (wopi.ts `save` with `keep`). */
export const keepWhileSent: KeepWhileSent = (fileId, lock, { bytes, over, byItself }, send) => {
  const user = person();
  if (!user || !fileId) return send(newId());
  return inTurn(fileId, async () => {
    const save = newId();
    // Its own bytes, not a view of more: a view would keep all the buffer it is of.
    const own = bytes.byteLength === bytes.buffer.byteLength ? bytes : bytes.slice();
    const kept = await changeWritten<Left>(NAME, user, (all) => void (all[fileId] = { bytes: own, over, byItself, save, lock, name: nameOf(fileId) }));
    if (kept) told?.postMessage({ user, fileId });
    try {
      return await send(save);
    } finally {
      if (kept) await letGo(user, fileId, save);
    }
  });
};

const letGo = (user: string, fileId: string, save: string) => changeWritten<Left>(NAME, user, (all) => {
  if (all[fileId]?.save === save) delete all[fileId];
});

const hex = (digest: ArrayBuffer) => Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
const same = (one: Uint8Array, other: Uint8Array) => one.length === other.length && one.every((byte, at) => byte === other[at]);

/**
 * Whether the file's newest version in the drive is these bytes: by its checksum, where this browser makes one (a
 * page it calls secure), else by its content, where it is open (`file`); false where neither can be told.
 */
async function inDrive(fileId: string, bytes: Uint8Array, file?: Host): Promise<boolean> {
  const digest = await crypto.subtle?.digest("SHA-256", bytes as BufferSource).catch(() => null);
  if (digest) {
    const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=sha256Checksum`).catch(() => null);
    const sum = response?.ok ? ((await response.json().catch(() => null)) as { sha256Checksum?: string } | null)?.sha256Checksum : undefined;
    if (sum) return sum === hex(digest);
  }
  const now = file ? await file.content().catch(() => null) : null;
  return Boolean(now && same(now.bytes, bytes));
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
  const left = (await readWritten<Left>(NAME, user))[fileId];
  if (!left?.bytes || typeof left.save !== "string") return;
  await carriedOn(left.save);
  await whereFree(fileId, async () => {
    const done = () => letGo(user, fileId, left.save);
    if (await inDrive(fileId, left.bytes)) return done();
    const opened = await openForEditing(fileId).catch((error: unknown) => {
      if (error instanceof NotOpened && (error.status === 403 || error.status === 404)) return null;
      throw error;
    });
    const name = left.name || fileId;
    // Out of the person's reach now: what they changed is in a copy of their own.
    if (!opened) {
      await uploadFile(new File([left.bytes as BlobPart], copyName(name), { type: typeOf(name) }));
      return done();
    }
    const file = host(opened);
    const apart = async () => {
      await keepApart(file, left.bytes, name, typeOf(name));
      if (opening) sayKeptApart(fileId);
      await done();
    };
    if (!opened.canWrite) return apart();
    // Someone edits it now: it waits for them, as two would write over each other.
    if (!(await file.lock(left.lock))) return;
    // Kept while it goes, as an open editor keeps it: a large file on a slow line takes minutes.
    const keep = window.setInterval(() => void file.refresh(left.lock).catch(() => null), renewEvery);
    try {
      await file.save(left.lock, left.bytes, { from: { version: left.over, bytes: left.bytes, changed: true }, byItself: left.byItself });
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
  if (!user || !(fileId in (await readWritten<Left>(NAME, user)))) return;
  await inTurn(fileId, () => sendLeft(user, fileId, true)).catch(() => undefined);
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
  const all = () => void readWritten<Left>(NAME, user).then((left) => Object.keys(left).forEach(send), () => undefined);
  const heard = ({ data }: MessageEvent<{ user?: string; fileId?: string }>) => {
    if (data?.user === user && data.fileId) send(data.fileId);
  };
  all();
  told?.addEventListener("message", heard);
  window.addEventListener("online", all);
  return () => {
    told?.removeEventListener("message", heard);
    window.removeEventListener("online", all);
  };
}
