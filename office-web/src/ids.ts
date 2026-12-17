/**
 * A new ID nothing else has. Not crypto.randomUUID, which a browser gives
 * only to a page it calls secure: a server on the home or office network,
 * opened by its plain address, isn't one.
 */
export const newId = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
