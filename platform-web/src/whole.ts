// The files of an app's screen this browser keeps, kept whole. Its frame has
// no origin and may ask for nothing itself, and the browser asks the server
// only whether the app is still the one whose files it has: one it kept cut
// short (shared-web wholeFiles.ts) left the screen blank or half dressed until
// the app's next version. The server says with the app how large each file
// is; once the screen has come and the page is at rest, the copies kept here
// are measured against that, nothing asked of the server, those cut short
// fetched anew, and the screen drawn again unless the person is at work in
// it. Chrome keeps nothing that such a frame reads; the page it opens is
// never kept (internal/platform/screens.go).
import { started } from "@leafen/shared-web/appFiles";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { mendFolder } from "@leafen/shared-web/wholeFiles";

/** Where an app's files are for the person, and the size of each but its pages, by its name there. */
export type ScreenFiles = { folder: string; sizes: Record<string, number> };

/** Measures the app's files kept here once its screen has come in the frame. */
export function keepScreenWhole(frame: HTMLIFrameElement, files: ScreenFiles): void {
  const { pathname: folder } = new URL(serverPath(files.folder), window.location.href);
  const list = Object.fromEntries(Object.entries(files.sizes).map(([name, size]) => [new URL(folder + name, window.location.origin).pathname, size]));
  const measure = async () => {
    if ((await mendFolder({ folder, list }, { unseen: () => true })) && !started()) frame.src = `${frame.src}`;
  };
  const idle = window.requestIdleCallback ?? ((then: () => void) => window.setTimeout(then, 1_000));
  frame.addEventListener("load", () => idle(() => void measure(), { timeout: 5_000 }), { once: true });
}
