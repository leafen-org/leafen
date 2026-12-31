import { bytesToBase64 } from "./collaborationCrdtCodec";
import { copiesLetGoElsewhere } from "./dataEpoch";
import { newId } from "./ids";
import { localEncryptionMode, localLockOnlineOnly } from "./localLock";
import { leavingOverflow, leavingTextListName as storageName } from "./nativeLeavingOverflow";
import { leavingKeptElsewhere } from "./leavingKeptElsewhere";
import { thisTab } from "./typedDrafts";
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
 * It lies in the list itself, which the page opening next reads whatever
 * became of the page before, and where the browser may finish it a copy is
 * kept in IndexedDB too, as a change written down so is, the list naming it
 * beside the text (nativeLeavingOverflow.ts copy): in the list alone, which
 * the browser writes to the disk a while later, it went with a browser killed
 * in the minute after its tab closed, and nothing else here held that text
 * (typing kept at each key, typedDrafts.ts, is a field's, not a page's
 * text); in IndexedDB alone, named in the list, it went with a page reloaded
 * at once, the browser not finishing that write (2026-12-18: the line typed
 * after Enter in 7 new pages of 24, each reloaded the moment it showed, came
 * back empty for good). A copy goes with the text the list holds, never read
 * while that is there. Only text more than the list carries, or with no room
 * left for it, is kept in IndexedDB alone, named in the list (2026-12-06:
 * the words of 30,000 lines pasted, the tab closed at once, were more than
 * the list took, and the lines came back empty).
 * The browser may end a closed tab before it finishes writing there, most of
 * all one closed while at the back: the list then names text that is
 * nowhere. It names the tab that wrote it too, so once that tab is gone what
 * isn't there whole never will be, and its name goes at the next look
 * (leftPageTextSend.ts). Looked at once, it stayed there till another tab
 * went or Leafen was opened again.
 */

// The most a page's text written down as it goes carries in the list, in characters: some half of what a site's
// localStorage holds, the rest left for the changes written down with it. Past a quarter of a million characters it
// was kept in IndexedDB alone, which a reload at once lost (2026-12-18: 250,000 characters typed at once, the page
// reloaded the moment they showed, came back empty one time in three).
const WRITTEN_DOWN_MOST = 2 * 1024 * 1024;
// A text kept elsewhere is named in the list by its key there after this mark, which no base64 text holds.
const ELSEWHERE = "@";
// A copy kept elsewhere of a text the list holds is named in it after this mark: it goes with that text, never read.
const COPY = "@@";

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
  if (typeof localStorage === "undefined" || localEncryptionMode(userId) === "passphrase" || copiesLetGoElsewhere(userId)) return false;
  try {
    const sealed = sealWrittenDown(userId, sealedTo(userId, pageId), update);
    if (sealed === null) return false;
    const written = readWrittenDown(userId);
    const text = sealed === "clear" ? bytesToBase64(update) : sealed;
    const listed = (...entries: string[]) => JSON.stringify({ ...written, [pageId]: [...(written[pageId] ?? []), ...entries] });
    const key = `text:${pageId}:${Date.now()}:${newId()}:${thisTab()}`;
    const overflow = leavingOverflow(userId);
    // In the list itself while it has room, a copy kept elsewhere beside it where the browser may finish that.
    const copied = overflow.copy(key, text);
    const raw = copied ? listed(text, `${COPY}${key}`) : listed(text);
    if (raw.length <= WRITTEN_DOWN_MOST) {
      try {
        localStorage.setItem(storageName(userId), raw);
        return true;
      } catch {
        // No room left: kept elsewhere alone, below.
      }
    }
    if (!copied && !overflow.write(key, text)) return false;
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
// came whole, undefined for one that isn't whole yet; throws while it can't be read.
async function entryText(userId: string, entry: string): Promise<string | null | undefined> {
  if (!entry.startsWith(ELSEWHERE)) return entry;
  // Its key names when it was kept and by which tab.
  const key = entry.slice(ELSEWHERE.length), [, , at, , tab] = key.split(":");
  return leavingKeptElsewhere(leavingOverflow(userId), { key, at: Number(at), tab });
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
  for (const entry of entries) {
    if (entry.startsWith(ELSEWHERE)) leavingOverflow(userId).drop(entry.slice((entry.startsWith(COPY) ? COPY : ELSEWHERE).length));
  }
}

const moving = new Map<string, Promise<boolean>>();
// The pages whose text kept elsewhere wasn't whole yet when last looked at.
const notWhole = new Set<string>();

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
    // A tab online only under the lock keeps no copy to put it in (appendYgoRecoveryUpdate): it stays written down.
    if (typeof localStorage === "undefined" || localLockOnlineOnly(userId)) return false;
    const texts = readWrittenDown(userId)[pageId];
    if (!texts?.length) return false;
    // A sealed one that doesn't open here now stays written down, and so does one not whole yet (pageTextOnItsWay).
    const unopened: string[] = [];
    notWhole.delete(name);
    for (const entry of texts) {
      if (entry.startsWith(COPY)) continue;
      const text = await entryText(userId, entry);
      if (text === null) continue;
      if (text === undefined) notWhole.add(name);
      const bytes = text === undefined ? null
        : writtenDownSealed(text) ? await openWrittenDown(userId, sealedTo(userId, pageId), text) : bytesOf(text);
      // A tab's own text alone is written down: whoever wrote in it is of this device.
      if (bytes) await appendYgoRecoveryUpdate(userId, pageId, bytes, true, [...(await import("yjs")).parseUpdateMeta(bytes).from.keys()]);
      else unopened.push(entry);
    }
    // A copy kept elsewhere goes, unread, once the page's texts in the list went: in the copy here, it is there already.
    if (unopened.length) unopened.push(...texts.filter((entry) => entry.startsWith(COPY)));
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

/** Whether text of any of an account's pages still lies written down here, not yet in its page's copy. */
export function pageTextWrittenDown(userId: string): boolean {
  return typeof localStorage !== "undefined" && Object.keys(readWrittenDown(userId)).length > 0;
}

/**
 * Whether text named for one of an account's pages wasn't whole yet when last
 * looked at: it lands in a moment, or its tab went first and its name is left
 * for the next look to take off (leftPageTextSend.ts).
 */
export function pageTextOnItsWay(userId: string): boolean {
  const written = readWrittenDown(userId);
  return [...notWhole].some((name) => {
    const [of, pageId] = JSON.parse(name) as [string, string];
    return of === userId && Boolean(written[pageId]?.length);
  });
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
  // The key the page's text is written down sealed with is made ready as the page opens (writtenDownSeal.ts), and the
  // store it is put in opened: as the page goes there is no time for either.
  prepareWrittenDownSeal(userId);
  leavingOverflow(userId);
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
