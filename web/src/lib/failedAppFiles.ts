// The app's own build files (its modules and styles under /assets/) that
// failed to load in this page, by address: each is fetched before the page
// loads again for them. A screen's code comes with a <link> for it and the
// code it needs first, so a file that didn't come is heard as that link's
// error, also where the failure itself names no file (Safari's).
//
// On an iPhone home screen web app a new load of the page alone didn't
// bring such a file: two reloads in a row failed on the same file the
// server had again, and the page opened only once the file had been
// fetched (2026-12-10, iPhone 17 simulator, iOS 27) — a browser keeping
// the failed file as it was until something asks for it again. Asked for
// past every cache here, through the offline worker where it is in charge
// (which keeps what comes), the next load gets the file.

const FETCH_AGAIN_MS = 5_000;
const failed = new Set<string>();

function noteFailedLoad(event: Event) {
  const target = event.target;
  const address = target instanceof HTMLLinkElement ? target.href : target instanceof HTMLScriptElement ? target.src : "";
  if (!address) return;
  try {
    const url = new URL(address, window.location.href);
    if (url.origin === window.location.origin && url.pathname.startsWith("/assets/")) failed.add(url.href);
  } catch {
    // Not an address of this app's.
  }
}

if (typeof window !== "undefined") window.addEventListener("error", noteFailedLoad, true);

/**
 * Fetches again, past every cache, the build files that failed in this page,
 * resolving once they have come — or failed, or a few seconds passed: the
 * page loads again then as it would have. Resolves at once where none did.
 */
export async function fetchFailedAppFilesAgain(): Promise<void> {
  if (failed.size === 0) return;
  const asks = [...failed].map((address) => fetch(address, { cache: "reload", credentials: "same-origin" })
    .then((answer) => { if (answer.ok) failed.delete(address); }, () => {}));
  let timer = 0;
  const late = new Promise<void>((done) => { timer = window.setTimeout(done, FETCH_AGAIN_MS); });
  await Promise.race([Promise.all(asks), late]);
  window.clearTimeout(timer);
}
