// Whether a page of Leafen's own came in a frame of another's: one of the
// drive's windows over an editor of the office's, a file as the drive shows it
// over the messenger, a site in its editor. The browser shows one lost on its
// way as a page of its own, opaque and for good, and one that lay over a whole
// editor left no way back to it. This page can read a page of its own server's
// and not the browser's: that is how it is told, from the moment it stands
// there — on a slow line what it needs may yet take long to come. It is sent for
// again as a document's preview is (previewCame.ts), once the server answers. One that
// came without its scripts has them again by itself (wholeFiles.ts).
import { previewCame, type PreviewCame } from "./previewCame";

type Told = {
  /** The page is there. */
  came?: () => void;
  /** It can't be had now, and is sent for at once by what is handed; and, null, it is on its way again. */
  away: (again: (() => void) | null) => void;
};

/** The page in a frame, null while the browser's own stands there, or none yet. */
function pageIn(frame: HTMLIFrameElement): Document | null {
  try {
    const page = frame.contentDocument;
    return page && page.URL !== "about:blank" ? page : null;
  } catch {
    return null;
  }
}

/** Whether the page in a frame, one of Leafen's own, has drawn anything. */
export const ownPageDrawn = (frame: HTMLIFrameElement): boolean => (pageIn(frame)?.getElementById("root")?.childElementCount ?? 0) > 0;

/** Follows a frame just sent to one of Leafen's own pages, till it is there; answers how to stop. */
export function ownFrameCame(frame: HTMLIFrameElement, { came, away }: Told): () => void {
  const address = frame.src;
  // Leafen's app has its pages of its own, and its server's can't be read from them.
  if (new URL(address).origin !== window.location.origin) return () => undefined;
  let coming: PreviewCame;
  const follow = () => {
    coming = previewCame(frame, {
      seen: () => pageIn(frame) !== null,
      away: (is) => away(is ? () => coming.now() : null),
      // The server has it, and something on this device keeps it from coming.
      failed: () => away(() => {
        away(null);
        coming.stop();
        follow();
        frame.src = address;
      }),
    });
  };
  const loaded = () => {
    if (pageIn(frame)) coming.ready(() => came?.());
  };
  follow();
  frame.addEventListener("load", loaded);
  return () => {
    frame.removeEventListener("load", loaded);
    coming.stop();
  };
}
