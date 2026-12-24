// What an app's page read is kept in this browser and handed to it as it
// opens again: Chrome keeps nothing that a frame with no origin reads, so an
// app's pictures and sounds came from the server at every opening. Leafen's
// own script in the app's pages (internal/appframe/kept.go) asks for them
// and tells what its page read, to the page around its frame — the app
// platform's (platform-web keptFiles.ts), or for a page plugin the pages'
// own (web useAppFilesKept.ts):
//
//   screen → frame: { leafen: "kept", page }          (what is kept for it?)
//                 | { leafen: "reads", page, files, fetched, faces }  (what the page read from the server, which of it with a request of its own, and the fonts it drew with, once it loaded and as it goes on)
//   frame → screen: { leafen: "kept", files: [[name, blob]…], sheets: [[name, text]…] }
//
// The files are of this app's own package as it is installed now (its
// digest), by the names the server lists: a screen gets no other app's, and
// nothing it couldn't read itself at its own address. How they are kept, and
// when they go, is appFilesKept.ts.
import { isKept, keepPageRead, keptForPage, type Face } from "./appFilesKept";

/** Said to the screen's page by its frame's name: something is kept for it, and it waits for that before it reads anything (internal/appframe/kept.go). */
export const KEPT_NAME = "leafen-kept";

export type Opening = {
  /** The app, by the name its files are kept under (appFilesKept.ts). */
  app: string;
  /** The package installed now. */
  digest?: string;
  /** Where the screen opens for this person, and the folder its files are in there. */
  address: string;
  folder: string;
  /** The files and their sizes, by their names in the folder, as the server says them; none where it doesn't. */
  sizes: () => Promise<Record<string, number>>;
  /** Says something to the screen. */
  say: (message: object) => void;
};

/** Takes a message of the screen's where it is one of those above, and says whether it was. */
export type Takes = (message: { leafen?: unknown; page?: unknown; files?: unknown; fetched?: unknown; faces?: unknown }) => boolean;

/** Reads what is kept for the page a screen opens at, and hands it over as the page asks; `kept` says whether there is anything, for its frame's name. */
export function handsKept({ app, digest, address, folder, sizes, say }: Opening): { kept: boolean; takes: Takes } {
  const base = new URL(folder, window.location.href);
  const keptOf = async (page: string) => (digest ? keptForPage(app, digest, page, sizes).catch(() => null) : null);
  const first = decodeURIComponent(new URL(address, window.location.href).pathname.slice(base.pathname.length));
  const reading = keptOf(first);
  return {
    kept: Boolean(digest) && isKept(app, digest ?? "", first),
    takes: ({ leafen, page, files: read, fetched, faces }) => {
      if (leafen !== "kept" && leafen !== "reads") return false;
      if (!digest || typeof page !== "string" || page.length > 300) return true;
      if (leafen === "kept") {
        void (page === first ? reading : keptOf(page)).then((handed) => say({ leafen: "kept", files: [], sheets: [], ...handed }));
      } else {
        const names = texts(read);
        const drawn = list(faces).filter((face): face is Face => typeof (face as Face | null)?.family === "string");
        void sizes().then((listed) => keepPageRead({ app, digest, page, folder: base.href, sizes: listed, names, fetched: texts(fetched), faces: drawn })).catch(() => undefined);
      }
      return true;
    },
  };
}

const list = (given: unknown): unknown[] => (Array.isArray(given) ? given : []);
const texts = (given: unknown) => list(given).filter((each): each is string => typeof each === "string");
