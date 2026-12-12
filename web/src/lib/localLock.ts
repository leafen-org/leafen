import {
  createBrowserLocalLockGateRuntime,
  type LocalBoxGate,
  type LocalEncryptionMode,
} from "./localLockGate";
import {
  changeLocalPassphraseBox,
  createLocalPassphraseBox,
  localPassphraseBoxFound,
  openLocalPassphraseBox,
  removeLocalPassphraseBox,
  type LocalPassphraseBoxOptions,
} from "./localPassphraseBox";
import type { LocalSecretBox } from "./localSecretBox";

export type { LocalBoxGate, LocalEncryptionMode } from "./localLockGate";

const gate = createBrowserLocalLockGateRuntime();

/** The account's own choice on this device: another account's lock is not its. */
export function localEncryptionMode(userId: string): LocalEncryptionMode {
  return gate.localEncryptionMode(userId);
}

export function setLocalEncryptionMode(userId: string, mode: LocalEncryptionMode): void {
  gate.setLocalEncryptionMode(userId, mode);
}

export function lockBoxName(userId: string): string {
  return `leafen-lock:${userId}`;
}

export function onLocalEncryptionModeChange(
  listener: () => void,
): () => void {
  return gate.onModeChange(listener);
}

export function awaitLocalBox(userId: string): Promise<LocalBoxGate> {
  return gate.awaitLocalBox(userId);
}

export function localBoxIfSettled(userId: string): LocalBoxGate | "pending" {
  return gate.localBoxIfSettled(userId);
}

export function localLockPending(userId: string): boolean {
  return gate.localLockPending(userId);
}

/**
 * Opens the account's lock with its passphrase. It only opens a box there:
 * what is typed to unlock never becomes a passphrase. None there — taken
 * away meanwhile, the lock turned off in another tab — and the account opens
 * with the device's key.
 */
export async function unlockLocalData(
  userId: string,
  passphrase: string,
): Promise<"ok" | "no-lock" | "unavailable" | "wrong-passphrase"> {
  const result = await openLocalPassphraseBox(lockBoxName(userId), passphrase);
  if ("error" in result) {
    if (result.error === "missing") gate.knowBox(userId, false);
    return result.error === "missing" ? "no-lock" : result.error;
  }
  gate.prime(userId, result.box);
  return "ok";
}

/**
 * Before the lock asks: whether the account has a box on this device at all.
 * Without one there's nothing sealed to open — another account's lock, or
 * one kept by an earlier version for the whole address — so it opens with
 * the device's key, unasked; true then. One that can't be read asks as before.
 */
export async function settleLockWithoutBox(userId: string): Promise<boolean> {
  const found = await localPassphraseBoxFound(lockBoxName(userId));
  if (found === "unknown" || !gate.localLockPending(userId)) return false;
  gate.knowBox(userId, found === "present");
  return found === "absent";
}

export async function changeLocalDataPassphrase(
  userId: string,
  currentPassphrase: string,
  nextPassphrase: string,
  options?: Pick<LocalPassphraseBoxOptions, "onFailure">,
): Promise<ReturnType<typeof changeLocalPassphraseBox> extends Promise<infer Result> ? Result : never> {
  return changeLocalPassphraseBox(
    lockBoxName(userId),
    currentPassphrase,
    nextPassphrase,
    options,
  );
}

export function createLocalDataPassphraseBox(
  userId: string,
  passphrase: string,
  options?: Pick<LocalPassphraseBoxOptions, "onFailure">,
) {
  return createLocalPassphraseBox(lockBoxName(userId), passphrase, options);
}

export function removeLocalDataPassphraseBox(userId: string): Promise<void> {
  return removeLocalPassphraseBox(lockBoxName(userId));
}

export function skipLocalLock(userId: string): void {
  gate.skip(userId);
}

/** Whether this tab goes on online only, by its choice at the lock: what this device keeps isn't opened here. */
export function localLockOnlineOnly(userId: string): boolean {
  return gate.localEncryptionMode(userId) === "passphrase" && gate.localBoxIfSettled(userId) === null;
}

/** Takes back this tab's choice of online only: the lock asks again (LocalLockGateRuntime.askAgain). */
export function askLocalLockAgain(userId: string): boolean {
  return gate.askAgain(userId);
}

export function primeUnlockedGate(userId: string, box: LocalSecretBox): void {
  gate.prime(userId, box);
}

export function resetGateToDevice(userId: string): void {
  gate.resetToDevice(userId);
}
