/** A new error reference, as the pages make one: LF-, twelve and six hexadecimal digits. */
export function newErrorReference(): string {
  const bytes = new Uint8Array(9);
  globalThis.crypto.getRandomValues(bytes);
  const value = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("").toUpperCase();
  return `LF-${value.slice(0, 12)}-${value.slice(12)}`;
}
