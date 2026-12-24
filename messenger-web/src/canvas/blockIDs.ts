// The IDs a canvas's blocks have, made of the letters the server makes its own of.
const LETTERS = "abcdefghijklmnopqrstuvwxyz0123456789";

export function newID(): string {
  return [...crypto.getRandomValues(new Uint8Array(20))].map((byte) => LETTERS[byte % LETTERS.length]).join("");
}
