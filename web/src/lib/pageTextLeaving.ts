import { bytesToBase64 } from "./collaborationCrdtCodec";
import { newId } from "./ids";
import { localEncryptionMode } from "./localLock";
import { leavingOverflow, leavingTextListName as storageName } from "./nativeLeavingOverflow";
import { appendYgoRecoveryUpdate, replayYgoRecoveryUpdates as replayKeptCopy } from "./ygoRecoveryLog";
import { openWrittenDown, prepareWrittenDownSeal, sealWrittenDown, writtenDownSealed } from "./writtenDownSeal";

/*
 * A page's own text this tab wrote and hadn't put in the page's copy here
 * (ygoRecoveryLog.ts) as the page went — held behind the block changes
 * made before it (textBehindBlockChanges.ts), or collected for the copy's
 * next write (collaborationRecovery.ts) — has no time for the copy's store,
 * which writes only after the page is gone. It is written down at once, as
 * a page's changes are as it goes (nativePageMutationLeaving.ts), and put in
 * the copy, as this device's own text, as a tab of the browser still open
 * takes what tabs gone left (leftPageTextSend.ts), or before the copy is
 * next read: the page opens with it, and the room takes it behind the page's
 * changes kept here (pageTextBehindKeptChanges.ts), as text a tab closed
 * offline left (2026-12-07: the words of 30,000 lines pasted, their tab
 * closed, reached the server only once the page was opened again, though
 * the tab beside it sent the lines within seconds).
 * Written down and in the copy too, it is the same text twice, which the
 * page takes once. (A line typed after Enter, the page reloaded at once, was
 * gone 3 times in 8: its block came back empty.) Under the passphrase lock
 * nothing is written down as it is: such text waits for the copy, as before;
 * under the device's own key it is written down sealed, as the copy is
 * (writtenDownSeal.ts).
 * Text more than the list carries, or with no room left for it, is kept in
 * IndexedDB as a change written down so is (nativeLeavingOverflow.ts), named
 * in the list (2026-12-06: the words of 30,000 lines pasted, the tab closed
 * at once, were more than the list took, and the lines came back empty).
 */

// The most a page's text written down as it goes carries in the list, in characters.
const WRITTEN_DOWN_MOST = 256 * 1024;
// A text kept elsewhere is named in the list by its key there after this mark, which no base64 text holds.
const ELSEWHERE = "@";
// How long text kept elsewhere may take to read whole: not whole by then, it went with its page.
const ELSEWHERE_SETTLES_MS = 60_000;

type WrittenDown = Record<string, string[]>;

function readWrittenDown(userId: string): WrittenDown {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(storageName(userId)) ?? "{}");
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed as WrittenDown : {};
  } catch {
    return {};
  }
}

function bytesOf(text: string): Uint8Array {
  const binary = atob(text);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) bytes[index] = binary.charCodeAt(index);
  return bytes;
}

// What a page's text written down is sealed to: that page of that account.
const sealedTo = (userId: string, pageId: string) => JSON.stringify(["leafen-written-down-text", userId, pageId]);

/** Writes down a page's own text as the page goes, at once, whatever its size; false when it can't be (the lock, no key yet, no storage). */
export function writeDownPageText(userId: string, pageId: string, update: Uint8Array): boolean {
  if (typeof localStorage === "undefined" || localEncryptionMode(userId) === "passphrase") return false;
  try {
    const sealed = sealWrittenDown(userId, sealedTo(userId, pageId), update);
    if (sealed === null) return false;
    const written = readWrittenDown(userId);
    const text = sealed === "clear" ? bytesToBase64(update) : sealed;
    const listed = (entry: string) => JSON.stringify({ ...written, [pageId]: [...(written[pageId] ?? []), entry] });
    const raw = listed(text);
    if (raw.length <= WRITTEN_DOWN_MOST) {
      try {
        localStorage.setItem(storageName(userId), raw);
        return true;
      } catch {
        // No room left: kept elsewhere, below.
      }
    }
    const key = `text:${pageId}:${Date.now()}:${newId()}`;
    const overflow = leavingOverflow(userId);
    if (!overflow.write(key, text)) return false;
    try {
      localStorage.setItem(storageName(userId), listed(`${ELSEWHERE}${key}`));
      return true;
    } catch {
      overflow.drop(key);
      return false;
    }
  } catch {
    return false;
  }
}

// The text an entry of the list holds: its own, or the one kept elsewhere; null for one kept elsewhere that never
// came whole; throws while that can't be read yet.
async function entryText(userId: string, entry: string): Promise<string | null> {
  if (!entry.startsWith(ELSEWHERE)) return entry;
  const key = entry.slice(ELSEWHERE.length);
  const text = await leavingOverflow(userId).read(key);
  if (text !== null) return text;
  if (Date.now() - Number(key.split(":")[2]) > ELSEWHERE_SETTLES_MS) return null;
  throw new Error("Text kept elsewhere is not whole yet.");
}

/**
 * Names text kept elsewhere again in the list, under its page, when no list
 * names it (nativeLeavingUnnamed.ts): it is taken in then as text a tab gone
 * left. Whether the list could be written; undefined when `key` isn't a page's text.
 */
export function nameKeptTextAgain(userId: string, key: string): boolean | undefined {
  const [kind, pageId] = key.split(":");
  if (kind !== "text" || !pageId) return undefined;
  try {
    const written = readWrittenDown(userId);
    localStorage.setItem(storageName(userId), JSON.stringify({ ...written, [pageId]: [...(written[pageId] ?? []), `${ELSEWHERE}${key}`] }));
    return true;
  } catch {
    return false;
  }
}

function dropElsewhere(userId: string, entries: readonly string[]) {
  for (const entry of entries) if (entry.startsWith(ELSEWHERE)) leavingOverflow(userId).drop(entry.slice(ELSEWHERE.length));
}

const moving = new Map<string, Promise<boolean>>();

// One tab of the browser at a time moves an account's list: the list is one
// for them all, and a text moved by two would go into the copy twice.
async function oneTabAtATime(userId: string, work: () => Promise<boolean>): Promise<boolean> {
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  return locks ? await locks.request(`${storageName(userId)}:moving`, work) : work();
}

// Puts what was written down for the page into its copy, then takes it off
// the list: what another tab wrote down meanwhile stays for the next read.
// Whether it moved any.
function keepWrittenDown(userId: string, pageId: string): Promise<boolean> {
  const name = JSON.stringify([userId, pageId]);
  const running = moving.get(name);
  if (running) return running;
  const move = oneTabAtATime(userId, async () => {
    if (typeof localStorage === "undefined") return false;
    const texts = readWrittenDown(userId)[pageId];
    if (!texts?.length) return false;
    // A sealed one that doesn't open here now stays written down.
    const unopened: string[] = [];
    for (const entry of texts) {
      const text = await entryText(userId, entry);
      if (text === null) continue;
      const bytes = writtenDownSealed(text) ? await openWrittenDown(userId, sealedTo(userId, pageId), text) : bytesOf(text);
      if (bytes) await appendYgoRecoveryUpdate(userId, pageId, bytes, true);
      else unopened.push(entry);
    }
    const moved = texts.filter((text) => !unopened.includes(text));
    const now = readWrittenDown(userId);
    const left = (now[pageId] ?? []).filter((text) => !moved.includes(text));
    if (left.length) now[pageId] = left;
    else delete now[pageId];
    if (Object.keys(now).length) localStorage.setItem(storageName(userId), JSON.stringify(now));
    else localStorage.removeItem(storageName(userId));
    dropElsewhere(userId, moved);
    return moved.length > 0;
  }).catch(() => false).finally(() => { moving.delete(name); });
  moving.set(name, move);
  return move;
}

/** Puts the text written down for each of an account's pages into its copy here; the pages it moved some for. */
export async function keepWrittenDownPageTexts(userId: string): Promise<string[]> {
  if (typeof localStorage === "undefined") return [];
  const pages = Object.keys(readWrittenDown(userId));
  const moved = await Promise.all(pages.map((pageId) => keepWrittenDown(userId, pageId)));
  return pages.filter((_, at) => moved[at]);
}

// How long after another tab last wrote down a page's text the page open here takes it: a tab going writes all it has at once.
const WRITTEN_ELSEWHERE_MS = 1_000;

/**
 * Hears another tab of this browser write down the page's text as it went,
 * and calls `take` a moment after its last write: the page open here sends
 * it through its own room (collaboration.ts), as a page no tab shows has it
 * sent in the background (leftPageTextSend.ts). Returns what stops it.
 */
export function hearPageTextLeft(userId: string, pageId: string, take: () => void): () => void {
  if (typeof window === "undefined") return () => undefined;
  // The key the page's text is written down sealed with is made ready as the page opens (writtenDownSeal.ts).
  prepareWrittenDownSeal(userId);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const heard = (event: StorageEvent) => {
    if (event.key !== storageName(userId) || !event.newValue) return;
    try {
      const written: unknown = JSON.parse(event.newValue);
      if (!written || typeof written !== "object" || !(pageId in written)) return;
    } catch {
      return;
    }
    clearTimeout(timer);
    timer = setTimeout(take, WRITTEN_ELSEWHERE_MS);
  };
  window.addEventListener("storage", heard);
  return () => {
    clearTimeout(timer);
    window.removeEventListener("storage", heard);
  };
}

/** Reads a page's copy here (ygoRecoveryLog.ts), with the text written down as it last went put in it first; whether compacting it would change it. */
export async function replayYgoRecoveryUpdates(userId: string, pageId: string, apply: (update: Uint8Array) => void): Promise<boolean> {
  await keepWrittenDown(userId, pageId);
  return replayKeptCopy(userId, pageId, apply);
}

/** Forgets the text written down for an account, as its page copies are forgotten (signed out). */
export function forgetWrittenDownPageText(userId: string) {
  try {
    dropElsewhere(userId, Object.values(readWrittenDown(userId)).flat());
    localStorage.removeItem(storageName(userId));
  } catch {
    // Nothing was written down then.
  }
}
