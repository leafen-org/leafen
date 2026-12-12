import { aesGcmDecrypt, aesGcmEncrypt, importLocalDataKey, randomBytes, randomUUID, type LocalDataKey } from "./browserCrypto";
import type { gcm as Gcm } from "./browserCryptoScript";
import { holdGoingStartFor } from "./pageLeaving";
import { serverScopedName } from "./serverOrigin";
import { ygoRecoveryCustodyOf } from "./ygoRecoveryCustody";

/*
 * What a page writes down at once — its text as it goes (pageTextLeaving.ts),
 * its changes on their way (leavingChangeRecord.ts), a field's typing at each
 * key (typedDrafts.ts) — sealed then and there, as the page's copy here and
 * the store's changes are: until 2026-12-10 it lay in localStorage and
 * IndexedDB as it was under the device's own key, beside them. The browser's
 * crypto answers only later, and a page going has no later, so a tab holds a
 * key of the account's in memory — its bytes kept beside, sealed with the
 * device's key of the page copies — and seals with it in script (the audited
 * @noble AES-GCM, browserCryptoScript.ts), which answers at once. Read back,
 * the key's bytes are opened with the device's key again. The tabs of this
 * browser share the keys kept, each named by its id; a tab takes one kept, or
 * makes one. Until a tab has its key (its first moment) nothing is written
 * down, as under the passphrase lock; with the device's encryption turned off
 * it is written as it is, as everything this device keeps then. So the key is
 * made ready as soon as what writes down starts, not once the page's start
 * has settled: a page busy from its first second — 30,000 lines pasted a
 * second after it opened — never settled before it was closed, and nothing of
 * the paste was written down, neither its lines nor their words. The Mac or
 * Windows app closing a page waits for the key before the page writes down
 * what it holds (pageLeaving.ts holdGoingStartFor).
 * What is sealed carries the key's bytes as kept, sealed with the device's
 * key, so it opens with the device's key alone: the keys kept beside lie in
 * localStorage, which the browser writes to the disk seconds later, and a
 * browser killed in a tab's first seconds kept a row's title typed there,
 * sealed, but not the key made for it, and the title never went.
 */

type Ready = { id: string; bytes: Uint8Array<ArrayBuffer>; wrapped: string; gcm: typeof Gcm } | "clear";

const MARK = "~";
const ready = new Map<string, Ready>();
const preparing = new Map<string, Promise<void>>();
const opened = new Map<string, Promise<LocalDataKey | null>>();
const encoder = new TextEncoder();

const keysName = (userId: string) => serverScopedName(`leafen:written-down-keys:${userId}`);
const keyBound = (id: string) => encoder.encode(JSON.stringify(["leafen-written-down-key", id]));

function base64(bytes: Uint8Array): string {
  let binary = "";
  for (let at = 0; at < bytes.length; at += 0x8000) binary += String.fromCharCode(...bytes.subarray(at, at + 0x8000));
  return btoa(binary);
}

function unbase64(text: string): Uint8Array<ArrayBuffer> {
  const binary = atob(text);
  const bytes = new Uint8Array(binary.length);
  for (let at = 0; at < binary.length; at += 1) bytes[at] = binary.charCodeAt(at);
  return bytes;
}

function readKeys(userId: string): Record<string, string> {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(keysName(userId)) ?? "{}");
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed as Record<string, string> : {};
  } catch {
    return {};
  }
}

// The key kept beside, where a list written down names it: another tab may have written the keys over meanwhile.
function keepKey(userId: string, id: string, wrapped: string) {
  const keys = readKeys(userId);
  if (keys[id] === wrapped) return;
  localStorage.setItem(keysName(userId), JSON.stringify({ ...keys, [id]: wrapped }));
}

async function unwrap(device: LocalDataKey, id: string, wrapped: string): Promise<Uint8Array<ArrayBuffer>> {
  const [iv, data] = wrapped.split(".");
  return aesGcmDecrypt(device, unbase64(iv ?? ""), unbase64(data ?? ""), keyBound(id));
}

/** Makes the account's key for writing down ready in this tab, if it isn't: at once, as what writes down starts. */
export function prepareWrittenDownSeal(userId: string): void {
  if (ready.has(userId) || preparing.has(userId)) return;
  const going = (async () => {
    const custody = await ygoRecoveryCustodyOf(userId, "device");
    if (!custody) return;
    if (!custody.key) {
      ready.set(userId, "clear");
      return;
    }
    const { gcm } = await import("./browserCryptoScript");
    // Run once ahead of the first seal: cold, the script took a second over 5 MB that, run before, it seals in
    // under a tenth of one — and a page going has half a second.
    for (let turn = 0; turn < 3; turn += 1) gcm(randomBytes(32), randomBytes(12)).encrypt(new Uint8Array(64 * 1024));
    for (const [id, wrapped] of Object.entries(readKeys(userId))) {
      const bytes = await unwrap(custody.key, id, wrapped).catch(() => null);
      if (bytes) {
        ready.set(userId, { id, bytes, wrapped, gcm });
        return;
      }
    }
    const id = randomUUID(), bytes = randomBytes(32), iv = randomBytes(12);
    const wrapped = `${base64(iv)}.${base64(await aesGcmEncrypt(custody.key, iv, bytes, keyBound(id)))}`;
    keepKey(userId, id, wrapped);
    ready.set(userId, { id, bytes, wrapped, gcm });
  })().catch(() => undefined).finally(() => preparing.delete(userId));
  preparing.set(userId, going);
  holdGoingStartFor(going);
}

/**
 * The bytes as they are to be written down now, bound to `context`: sealed;
 * "clear" where the device's encryption is off (written as they are); null
 * while the tab has no key yet (not written down).
 */
export function sealWrittenDown(userId: string, context: string, bytes: Uint8Array): string | "clear" | null {
  const key = ready.get(userId);
  if (!key) {
    prepareWrittenDownSeal(userId);
    return null;
  }
  if (key === "clear") return "clear";
  keepKey(userId, key.id, key.wrapped);
  const iv = randomBytes(12);
  const data = key.gcm(key.bytes, iv, encoder.encode(context)).encrypt(bytes);
  return `${MARK}${key.id}.${key.wrapped}.${base64(iv)}.${base64(data)}`;
}

/** Whether a text written down is sealed (sealWrittenDown). */
export const writtenDownSealed = (text: string) => text.startsWith(MARK);

/**
 * The bytes a sealed text written down holds; null where they can't be opened
 * here (another device's key). One sealed before its key rode with it names
 * the key kept beside, and opens only while that is there.
 */
export async function openWrittenDown(userId: string, context: string, text: string): Promise<Uint8Array | null> {
  const parts = text.slice(MARK.length).split(".");
  const [id] = parts;
  const [wrapped, iv, data] = parts.length === 5 ? [`${parts[1]}.${parts[2]}`, parts[3], parts[4]]
    : [id ? readKeys(userId)[id] : undefined, parts[1], parts[2]];
  if (!id || !wrapped || !iv || !data) return null;
  let key = opened.get(id);
  if (!key) {
    key = ygoRecoveryCustodyOf(userId, "device").then(async (custody) => (
      custody?.key ? importLocalDataKey(await unwrap(custody.key, id, wrapped)) : null
    )).catch(() => null);
    opened.set(id, key);
  }
  const bytesKey = await key;
  if (!bytesKey) {
    opened.delete(id);
    return null;
  }
  try {
    return await aesGcmDecrypt(bytesKey, unbase64(iv), unbase64(data), encoder.encode(context));
  } catch {
    return null;
  }
}
