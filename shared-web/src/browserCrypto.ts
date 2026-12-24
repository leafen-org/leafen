// The browser's own crypto (crypto.randomUUID, crypto.subtle) is there only
// on a secure origin — https, or this computer's own address. Every app is
// also opened at a plain address on its network (http://192.168.…, a NAS or
// another computer), where it isn't: a screen that called it as its files
// were read drew nothing at all there. Every use of it in every app goes
// through here (scripts/check-web-app-boundaries.mjs), and what an app does
// where the browser has none is said beside each. The documents seal what
// they keep on a device too, and carry a crypto in script for that
// (web/src/lib/browserCrypto.ts, over this one). Random bytes
// (crypto.getRandomValues) are there on every origin.

/** The browser's crypto, or null on a page that isn't given it. */
export function browserSubtle(): SubtleCrypto | null {
  try {
    return globalThis.crypto?.subtle ?? null;
  } catch {
    return null;
  }
}

export function randomBytes(length: number): Uint8Array<ArrayBuffer> {
  return globalThis.crypto.getRandomValues(new Uint8Array(length));
}

export function bytesHex(bytes: Uint8Array): string {
  return Array.from(bytes, (value) => value.toString(16).padStart(2, "0")).join("");
}

/** A random (version 4) UUID, on every origin. */
export function randomUUID(): string {
  if (typeof globalThis.crypto?.randomUUID === "function") return globalThis.crypto.randomUUID();
  const bytes = randomBytes(16);
  bytes[6] = (bytes[6]! & 0x0f) | 0x40;
  bytes[8] = (bytes[8]! & 0x3f) | 0x80;
  const hex = bytesHex(bytes);
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

/** The SHA-256 of bytes in hex; null where the browser makes none, and the caller compares by something else. */
export async function browserSha256(bytes: Uint8Array): Promise<string | null> {
  const digest = await browserSubtle()?.digest("SHA-256", bytes as BufferSource).catch(() => null);
  return digest ? bytesHex(new Uint8Array(digest)) : null;
}
