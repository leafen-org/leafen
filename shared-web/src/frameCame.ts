// Whether what an app's screen opens with came: its page, and the scripts and
// styles written in it. The browser shows a frame whose page didn't come as a
// page of its own, blank, and Chrome says it loaded; Safari and Firefox say
// nothing. A page that came without its script stands there drawn, and nothing
// in it does anything. So Leafen's own script in the app's page
// (internal/appframe/came.go) tells the page around the frame that it is
// there, and what it lacks:
//
//   screen → frame: { leafen: "page", at }        (the page came, and runs)
//                 | { leafen: "missed", file }    (a script or a style written in it, or what that script imports, didn't come)
//                 | { leafen: "whole" }           (it has loaded, with all of it that came)
//                 | { leafen: "leaves", to }      (it goes, to where a link pressed in it leads; "" where the app's code went)
//
// An app of many pages goes from one to the next by itself, and one of those may not come either. What then stands in the
// frame is told from a picture or a file of words the app shows there, which has no script to say anything, by where the
// page before it said that it goes: only a page is to speak. Where that isn't known, by the server: one that doesn't
// answer now has handed over neither.
//
// What didn't come is asked of the server: a file the app's package hasn't is
// the app's own matter, and its screen is seen without it as ever. One rule for
// the app's own page, its places in a page and a guest's (platform-web
// opening.ts), and for a page plugin's frames (web useAppFrameReveal.ts).
import { standingOf, type Standing } from "./serverBack";

/**
 * How long a frame whose page says nothing is left alone before the server is asked; and, where the server answers for
 * it, how long it has yet, twice as long at each round — and no less than so many times what that answer took, as a page
 * with many frames, or a slow line, has them wait for one another. Chrome tells of one that failed, by its load: there
 * one that says nothing is on its way, but on a connection that is gone.
 */
export const UNSAID_MS = 1_500;
export const SLOW_MS = /Chrom(e|ium)\//u.test(navigator.userAgent) ? 12_000 : 3_000;
export const ANSWERS = 5;
/** How long after a frame loaded its page's word may come: a sealed frame is a process of its own. */
const WORD_MS = 300;
/** The most files a page is heard on: any more are told of by an app that makes them up. */
const MOST_FILES = 50;

type Opening = {
  /** Where the frame's page is, and the folder of the app's files. */
  address: string;
  folder: string;
  /** Whether the page around can see for itself that the page is there, which says nothing then: one of Leafen's own (ownFrameCame.ts). */
  seen?: () => boolean;
  /** The page is there, before any code of the app's: at each page the frame goes to, `on` where it went there from another. */
  page?: (on: boolean) => void;
  /** It has loaded, and nothing the app has is missing. */
  whole: () => void;
  /**
   * Something of it didn't come. `why` is what the server says of it now, `again` asks it anew.
   * Said once, for the frame to be opened anew. `on` where the page before it is gone, and nothing came in its place.
   */
  lost: (why: Lost, again: () => Promise<Lost>, on?: boolean) => void;
};

/** What the server says of a screen something of which didn't come: it answers for all of it, for its page and not for a file of it ("part"), or not at all; or it has no such page. */
export type Lost = Standing | "part";

export type FrameCame = {
  /** Follows an opening of the frame, from as it goes there: how many in a row before it had all of it answered for and yet lacked something; at another page of the app's than its first, where said. */
  start: (rounds: number, at?: string) => void;
  /** Takes a message of the frame's where it is one of those above, and says whether it was. */
  takes: (message: { leafen?: unknown; file?: unknown; at?: unknown; to?: unknown }) => boolean;
  /** The frame loaded, as the browser says it. */
  loaded: () => void;
  /** The app opened its channel: its page is there, though a server of an earlier release has no page say so. */
  opened: () => void;
  /** Runs `then` once the page is there with nothing missing: at once, or as the server has said so; never where something is. */
  settled: (then: () => void) => void;
  /** Whether the page is there. */
  here: () => boolean;
  /** Which page it is, or the one that didn't come: where the frame is opened anew. */
  at: () => string;
  /** It opened: what more of its page doesn't come is left as it is. Another page it goes on to is followed as the first was. */
  rest: () => void;
  stop: () => void;
};

/** Whether an address of the app's is a page's, which says that it came. */
const isPage = (address: string) => /\.html?$/iu.test(new URL(address).pathname);

const standing = (page: Standing, files: Standing[]): Lost => (page === "there" && files.includes("away") ? "part" : page);

export function frameCame({ address, folder, seen, page, whole, lost }: Opening): FrameCame {
  const own = new URL(folder, window.location.href).href;
  const missing = new Set<string>();
  let here = false;
  let over = true;
  let asking = false;
  // Given up on with no word of its page's: a slow line's may come all the same.
  let unheard = false;
  let timer = 0;
  let slow = SLOW_MS;
  let waiting: (() => void)[] = [];
  let at = new URL(address, window.location.href).href;
  // Where the page there went, "" where that isn't known: till the next says that it came.
  let goes: string | null = null;
  let gone = 0;
  const goOn = () => {
    if (over || !here || missing.size > 0) return;
    for (const then of waiting.splice(0)) then();
  };
  const rest = () => {
    over = true;
    waiting = [];
    window.clearTimeout(timer);
  };
  // As the browser reads it: one that climbs out of the folder ("ui/../..") is none of the app's.
  const inFolder = (said: string) => URL.canParse(said) && new URL(said).href.startsWith(own);
  const ownPage = (said: unknown): said is string => typeof said === "string" && inFolder(said) && isPage(said);
  // The browser says that what the page went to loaded, and it said nothing.
  const wentOn = async (to: string) => {
    const page = ownPage(to), now = await standingOf(to || at);
    if (goes !== to || !(now === "away" || now === "there" && page)) return;
    goes = null;
    here = false;
    if (page) at = to;
    rest();
    lost(now, () => standingOf(at), true);
  };
  // One seen there is there from then on, however long all it needs takes to come on a slow line.
  const isHere = () => (here ||= seen?.() ?? false);
  // `sure` that the page isn't there, by the browser's word; else it may be slow in coming, and has as long again.
  const look = async (sure: boolean): Promise<void> => {
    if (over || asking || isHere() && missing.size === 0) return;
    asking = true;
    const files = [...missing], asked = performance.now();
    const [page, ...each] = await Promise.all([at, ...files].map(standingOf));
    asking = false;
    if (over) return;
    files.forEach((file, index) => { if (each[index] === "none") missing.delete(file); });
    if (isHere() && missing.size === 0) return goOn();
    if (here && [...missing].some((file) => !files.includes(file))) return look(sure);
    if (!here && !sure && page === "there") {
      timer = window.setTimeout(() => { if (!here) void look(true); }, Math.max(slow, ANSWERS * (performance.now() - asked)));
      return;
    }
    const lacks = [...missing];
    rest();
    unheard = !here;
    lost(standing(page, each), async () => {
      const [again, ...others] = await Promise.all([at, ...lacks].map(standingOf));
      return standing(again, others);
    });
  };
  return {
    start: (rounds, to = address) => {
      rest();
      at = new URL(to, window.location.href).href;
      goes = null;
      window.clearTimeout(gone);
      slow = SLOW_MS * 2 ** rounds;
      over = here = unheard = false;
      missing.clear();
      timer = window.setTimeout(() => void look(false), UNSAID_MS);
    },
    takes: ({ leafen, file, at: where, to }) => {
      if (leafen !== "page" && leafen !== "missed" && leafen !== "whole" && leafen !== "leaves") return false;
      if (leafen === "leaves") {
        // As the page around opens it anew, it isn't the page there that goes on. And another site is none of the app's.
        if (over || here) goes = typeof to !== "string" || to === "" ? "" : inFolder(to) ? to : null;
        return true;
      }
      if (over && leafen !== "page") return true;
      if (leafen === "page") {
        // One that went on before it had opened too: a press in it, and what it asked for, are none of this one's.
        const on = here || over && !unheard;
        window.clearTimeout(timer);
        window.clearTimeout(gone);
        goes = null;
        if (ownPage(where)) at = where;
        here = true;
        over = unheard = false;
        missing.clear();
        waiting = [];
        page?.(on);
      } else if (leafen === "whole") {
        waiting.push(whole);
        goOn();
      } else if (typeof file === "string" && URL.canParse(file)) {
        const { origin, pathname } = new URL(file);
        if (!(origin + pathname).startsWith(own) || missing.size >= MOST_FILES) return true;
        missing.add(origin + pathname);
        void look(true);
      }
      return true;
    },
    loaded: () => {
      if (goes !== null) {
        const to = goes;
        window.clearTimeout(gone);
        gone = window.setTimeout(() => { if (goes === to) void wentOn(to); }, WORD_MS);
        return;
      }
      if (over || here) return;
      window.clearTimeout(timer);
      timer = window.setTimeout(() => { if (!here) void look(true); }, WORD_MS);
    },
    opened: () => {
      if (over || here) return;
      window.clearTimeout(timer);
      here = true;
      goOn();
    },
    settled: (then) => {
      waiting.push(then);
      goOn();
    },
    here: () => here,
    at: () => at,
    rest,
    stop: () => {
      rest();
      goes = null;
      window.clearTimeout(gone);
    },
  };
}
