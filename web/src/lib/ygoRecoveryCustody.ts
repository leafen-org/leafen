import { aesGcmDecrypt, aesGcmEncrypt, randomBytes, type LocalDataKey } from "./browserCrypto";
import { resolveLocalDurableStoreBox } from "./localDurableStoreBox";
import { awaitLocalBox } from "./localLock";
import { snapshotLocalSecretBoxSession, type LocalSecretBox } from "./localSecretBox";

/*
 * How this device keeps a page copy's updates (ygoRecoveryLog.ts): sealed as
 * the device keeps an account's records and its changes waiting to be sent
 * (recordCacheBrowserRuntime.ts, outboxBrowserRuntime.ts) — with the
 * device's own key, or with the passphrase lock's once it is on — in the
 * clear only where the device's encryption is turned off, and none at all
 * when the lock is on and this tab goes online only. Until 2026-12-09 a page's
 * text lay in the clear in IndexedDB whatever the lock said, beside records
 * and changes that were sealed.
 * The bytes are sealed as they are, with the account's key, bound to their
 * page's copy, so one can't be read as another page's.
 */

/** An update as it lies in IndexedDB: its bytes in the clear, or sealed. */
export type StoredYgoUpdate = { update: Uint8Array } | { sealed: { iv: Uint8Array; data: Uint8Array } };

/** The key an account's page copies are kept under (null: in the clear); null for none kept here. */
export type YgoRecoveryCustody = { key: LocalDataKey | null } | null;

const MAX_DATABASE_NAME_CHARACTERS = 256;
const deviceCustody = new Map<string, Promise<YgoRecoveryCustody>>();
const encoder = new TextEncoder();

function boxKey(box: LocalSecretBox): YgoRecoveryCustody {
  const session = snapshotLocalSecretBoxSession(box);
  return session ? { key: session.key } : null;
}

// The device's own key for the account's page copies, made once and kept.
function deviceSide(userId: string): Promise<YgoRecoveryCustody> {
  let found = deviceCustody.get(userId);
  if (!found) {
    found = resolveLocalDurableStoreBox({
      gate: "device",
      maxDatabaseNameCharacters: MAX_DATABASE_NAME_CHARACTERS,
      storeName: `leafen-page-copies:${userId}`,
      userId,
    }).then((custody) => (
      custody.kind === "sealed" ? boxKey(custody.box) : custody.kind === "plaintext" ? { key: null } : null
    ));
    deviceCustody.set(userId, found);
    found.catch(() => deviceCustody.delete(userId));
  }
  return found;
}

/** The key the account's page copies are kept under now, as the lock answered. */
export async function ygoRecoveryCustody(userId: string): Promise<YgoRecoveryCustody> {
  const gate = await awaitLocalBox(userId);
  if (gate === null) return null;
  return gate === "device" ? deviceSide(userId) : boxKey(gate);
}

/** The key a lock change takes the copies from or to: the passphrase's, or the device's own. */
export function ygoRecoveryCustodyOf(userId: string, key: LocalSecretBox | "device"): Promise<YgoRecoveryCustody> {
  return key === "device" ? deviceSide(userId) : Promise.resolve(boxKey(key));
}

const bound = (documentId: string) => encoder.encode(JSON.stringify(["leafen-page-copy", documentId]));

// Whether every update an account's page copies keep on this device lies
// sealed, as the walk over them found (sealYgoRecoveryInClear), kept beside
// the device's other marks: an update kept in the clear takes it off, so a
// page load walks the copies again only while one may lie in the clear.
const allSealedMark = (userId: string) => `leafen:v2:page-copies-sealed:${userId}`;
let clearKept = 0;

/** Whether the account's page copies here were all found sealed, none kept in the clear since. */
export function ygoRecoveryAllSealed(userId: string): boolean {
  try {
    return globalThis.localStorage?.getItem(allSealedMark(userId)) === "1";
  } catch {
    return false;
  }
}

/** How many updates this tab has kept in the clear: a walk notes its finding only if none came meanwhile. */
export const ygoRecoveryClearKept = () => clearKept;

/** The account's page copies here lie all sealed, as a walk begun at `since` (ygoRecoveryClearKept) found. */
export function noteYgoRecoveryAllSealed(userId: string, since: number): void {
  if (since !== clearKept) return;
  try {
    globalThis.localStorage?.setItem(allSealedMark(userId), "1");
  } catch {
    // Not kept: the next page load walks the copies again.
  }
}

/** An update of the account's page copies is kept in the clear here. */
export function noteYgoRecoveryInClear(userId: string): void {
  clearKept += 1;
  try {
    globalThis.localStorage?.removeItem(allSealedMark(userId));
  } catch {
    // Nothing to take off where nothing is kept.
  }
}

function copyOwner(documentId: string): string {
  try {
    const [userId] = JSON.parse(documentId) as unknown[];
    return typeof userId === "string" ? userId : "";
  } catch {
    return "";
  }
}

/** An update as it is to lie in IndexedDB under the custody. */
export async function storedYgoUpdate(
  custody: NonNullable<YgoRecoveryCustody>,
  documentId: string,
  update: Uint8Array,
): Promise<StoredYgoUpdate> {
  if (!custody.key) {
    noteYgoRecoveryInClear(copyOwner(documentId));
    return { update: update.slice() };
  }
  const iv = randomBytes(12);
  return { sealed: { iv, data: await aesGcmEncrypt(custody.key, iv, update, bound(documentId)) } };
}

/** Whether a record read from IndexedDB holds an update, in the clear or sealed. */
export function isStoredYgoUpdate(record: unknown): record is StoredYgoUpdate {
  if (!record || typeof record !== "object") return false;
  const { update, sealed } = record as { update?: unknown; sealed?: { iv?: unknown; data?: unknown } };
  return update instanceof Uint8Array || (sealed?.iv instanceof Uint8Array && sealed.data instanceof Uint8Array);
}

/** Whether a stored update lies in the clear. */
export const ygoUpdateInClear = (record: StoredYgoUpdate): record is { update: Uint8Array } => "update" in record;

/**
 * The bytes a stored update holds; null where it can't be opened here: sealed
 * under a key this custody hasn't (another lock's), or none to open it with.
 */
export async function openedYgoUpdate(
  custody: YgoRecoveryCustody,
  documentId: string,
  record: StoredYgoUpdate,
): Promise<Uint8Array | null> {
  if (ygoUpdateInClear(record)) return new Uint8Array(record.update);
  if (!custody?.key) return null;
  try {
    return await aesGcmDecrypt(custody.key, record.sealed.iv, record.sealed.data, bound(documentId));
  } catch {
    return null;
  }
}
