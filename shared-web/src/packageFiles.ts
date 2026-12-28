// The files of an editors' package, which the server gives at an address
// that names the package as it is (leafen-drive/drive/engine.go): its code, its
// WebAssembly, its fonts. A browser keeps them for good, as it does an app's
// build files, and can keep one cut short as it can one of those
// (wholeFiles.ts) — the editor then never opened a file in that browser
// again, the page loaded again or not. Where something of a package fails,
// the files the page read of it are measured against their sizes, which the
// server lists beside them, and those cut short are fetched anew; while
// nothing fails, nothing is asked.
import { loadPageAgainOnce, mendFolder, readKept, watchFolder, type WholeFolder } from "./wholeFiles";

/** How long a page that is loading again is waited for, before what failed goes on as failed. */
const GOING_MS = 10_000;

const packages = new Map<string, WholeFolder>();

// Something was written in the page since it opened: it isn't loaded again by itself.
let written = false;

/** Watches the files a page reads under a package's address, from before the first. */
export function watchPackage(base: string): WholeFolder {
  let where = packages.get(base);
  if (!where) {
    if (!packages.size) window.addEventListener("input", () => { written = true; }, { capture: true, once: true });
    where = { folder: base, list: `${base}app-files.json`, listStays: true };
    packages.set(base, where);
    watchFolder(where);
  }
  return where;
}

// The packages a file of which was fetched anew in this page: what else read it before, as it was, broke by it too.
const mended = new Set<string>();

/** Fetches anew the files of a package this browser kept cut short, or whose answer broke off (mendFolder). */
export async function mendPackage(base: string, options?: Parameters<typeof mendFolder>[1]): Promise<boolean> {
  const whole = await mendFolder(watchPackage(base), options);
  if (whole) mended.add(base);
  return whole;
}

/**
 * Fetches anew the files `which` takes of a package that fail nowhere when
 * they are cut short — a style sheet, a font that isn't kept compressed —,
 * where the page read one from a copy kept on this device; resolves as
 * mendPackage does.
 */
export async function mendQuietFiles(base: string, which: (path: string) => boolean): Promise<boolean> {
  const where = watchPackage(base);
  return readKept(base, { worker: true, which }) && mendFolder(where, { which });
}

/**
 * Loads the page again where what failed of a package was a file this
 * browser kept cut short, once that has come whole, here or for another of
 * its readers in this page: a module that broke as it was read stays broken
 * for as long as the page does. It comes back here
 * only where the page stays: nothing was cut short, something was written in
 * the page, what was waited for opened after all (`opened`), or the page
 * loaded again for this a moment ago.
 */
export async function openPageAgainWhole(base: string, { opened = () => false, ...files }: Parameters<typeof mendFolder>[1] & { opened?: () => boolean } = {}): Promise<void> {
  if (!((await mendPackage(base, files)) || mended.has(base)) || opened() || written || document.activeElement instanceof HTMLIFrameElement) return;
  if (loadPageAgainOnce(`:${base}`)) await new Promise((done) => window.setTimeout(done, GOING_MS));
}
