// Whether the page a document's preview is drawn in came. The file is handed
// to it once it says "ready", and one that was lost on its way, or whose
// script was, says nothing: the window stood blank for good. So it is followed
// as an app's screen is (frameCame.ts), and sent for again once the server
// answers. The file is still here then: it is handed over only once.
//
// One rule for the pages' previews (web DocumentPreview.tsx), and for the
// drive's and the messenger's (documentPreviewFrame.ts).
import { frameCame, type Lost } from "./frameCame";
import { askAgain, type Asking } from "./serverBack";

/** How often in a row the page is opened again where the server answers for all of it, and how soon the first time. */
const MOST_ROUNDS = 2;
const ROUND_MS = 500;
/** How often a file of it that alone doesn't come is asked for before the page is taken as it is. */
const MOST_ALONE = 3;

export type PreviewCame = {
  /** Takes what Leafen's own script in the page says (internal/appframe/came.go), and says whether it was that. */
  takes: (message: unknown) => boolean;
  /** The page listens: `give` hands it the file, once nothing of it is missing. */
  ready: (give: () => void) => void;
  /** Asks at once, as the person pressed for it. */
  now: () => void;
  stop: () => void;
};

/**
 * Follows a preview's frame, just sent to its page: `away` hears that the server doesn't answer, and that it does
 * again; `failed` that the page can't be had. `seen` tells of a page that can be read from here that it is there.
 */
export function previewCame(frame: HTMLIFrameElement, told: { away: (is: boolean) => void; failed: () => void; seen?: () => boolean }): PreviewCame {
  const address = frame.src;
  let rounds = 0, timer = 0, isAway = false;
  let asking: Asking | undefined;
  let hands: (() => void) | undefined;
  const says = (is: boolean) => {
    if (is === isAway) return;
    isAway = is;
    told.away(is);
  };
  const stop = () => {
    window.clearTimeout(timer);
    asking?.stop();
    came.stop();
    hands = undefined;
  };
  const hand = (give: () => void) => {
    stop();
    says(false);
    give();
  };
  const open = () => {
    asking?.stop();
    hands = undefined;
    says(false);
    came.start(rounds);
    frame.src = address;
  };
  // It has all it can have: drawn with that, where it listens at all.
  const settle = () => {
    if (hands) return hand(hands);
    stop();
    told.failed();
  };
  const lost = (why: Lost, look: () => Promise<Lost>) => {
    if (why === "none") return settle();
    if (why === "there") {
      rounds += 1;
      if (rounds > MOST_ROUNDS) settle();
      else timer = window.setTimeout(open, ROUND_MS * 2 ** (rounds - 1));
      return;
    }
    let alone = 0;
    asking = askAgain(async () => {
      const now = await look();
      if (now === "there") open();
      else if (now === "none" || now === "part" && (alone += 1) >= MOST_ALONE) settle();
      else {
        if (now === "away") says(true);
        return false;
      }
      return true;
    });
  };
  const came = frameCame({ address, folder: new URL(".", address).href, seen: told.seen, whole: () => undefined, lost });
  frame.addEventListener("load", came.loaded);
  came.start(rounds);
  return {
    takes: (message) => typeof message === "object" && message !== null && came.takes(message),
    ready: (give) => {
      hands = give;
      came.opened();
      came.settled(() => hand(give));
    },
    now: () => asking?.now(),
    stop: () => {
      frame.removeEventListener("load", came.loaded);
      stop();
    },
  };
}
