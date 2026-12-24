// What a page asks of the drive as it goes: to let go of the file's lock
// (hold.ts), to have a file made new and left as it was made go
// (untouchedNew.ts). The browser keeps such a request going past its page
// (keepalive), but every request of a page passes its worker (web/public/sw.js)
// first, and one the worker hasn't come to when the page is gone goes with it.
// So it was for a page left while it was still being read, the worker busy with
// its files: the file stayed held by no one, a blank one stayed in its folder.
// So the worker is asked to send it too, itself (web/public/sw-saves.js). What
// is asked so is done once, however often the drive hears it.
export type LastWords = { url: string; headers: Record<string, string>; body?: string };

export const LAST_WORDS = "leafen-office-last-words";

/** Has the page's worker, where it has one, send a POST the page sends itself as it goes. */
export function sentByWorkerToo(words: LastWords): void {
  navigator.serviceWorker?.controller?.postMessage({ type: LAST_WORDS, ...words });
}
