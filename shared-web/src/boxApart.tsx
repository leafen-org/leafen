// What is drawn over a page or beside it — a window, a menu, a card, a side
// sheet — each apart from the others: one that couldn't be drawn goes alone,
// and a line of the page says so with "Report issue" (boxFault.tsx in a
// service, web/src/components/BoxFaultToast.tsx in the pages). The page under it,
// what is being written there and the caret stay as they were, and the same
// box can be opened again. Without this the nearest boundary was the one round
// the whole screen, and a fault in a link's box took the document with it.
//
// Said where the boxes of a page are listed, not at each box: Boxes takes
// whatever is in it apart, one after another, the lists in it as well, so that
// a box added to a list later is one of them. The pages, whose windows are
// drawn from the part that opens each, have none of those lists: their build
// takes each such part apart as it is made (web/scripts/boxes-apart.mjs). A box
// given `onClose` (or `close`), as nearly all are, is closed by it, as the
// person would have: whoever opened it goes on as after that. A part without
// one stands there by itself — cards beside the words, a count at the foot —
// and is drawn anew a moment later, which what it is drawn of has mostly
// changed for; one that goes on failing, ever less often. One that opens what
// it draws by itself (`own`: a button with its menu) is drawn anew at once,
// that closed. Another box in the same place, or the same one opened again, waits
// for nothing of the one before.
//
// Code that didn't come because the server went to a new build while the page
// stayed open is no fault: the box closes, and the page's own notice of the
// new version (newVersion.ts) says why. A page that mends such code itself has
// those go on to what does (boxFaultsElsewhere).
import { Children, Component, Fragment, isValidElement, type ReactNode } from "react";
import { newErrorReference } from "./errorReference";
import { anotherBuildServed, codeDidNotCome } from "./newVersion";

/** How long after a fault a part still there is drawn anew, in ms: at first, and at most, twice as long after each. */
const anewAfter = 2_000, anewAtMost = 60_000;
/** A part that goes on failing is said once in this long, in ms. */
const saidAgainAfter = 60_000;
/** Faults this far apart, in ms, are none of one another's; and how many of them a part that opens what it draws is drawn anew after at once. */
const apartAfter = 2 * anewAtMost, atOnceAtMost = 5;

/** A box gone: closed, or a part not shown; and the fault it went of. */
export type BoxFault = { closed: boolean; reference: string; error: unknown };
let said: BoxFault | null = null;
const heard = new Set<() => void>();
const say = (now: BoxFault | null) => {
  said = now;
  for (const hear of heard) hear();
};
/** Runs `hear` as a box goes, and as its line does; returns what ends that. */
export const followBoxFault = (hear: () => void) => {
  heard.add(hear);
  return () => void heard.delete(hear);
};
/** The box whose line is said now, or null. */
export const boxFaultSaid = (): BoxFault | null => said;
/** The line has been said long enough. */
export const boxFaultRead = (): void => say(null);

let after: () => void = () => undefined;
/** What the page does once a box that couldn't be drawn is gone: the keys pressed for it, and what was typed for it, wait for it no more. */
export const afterBoxFault = (does: () => void): void => void (after = does);

let elsewhere: (error: unknown) => boolean = () => false;
/** Which faults another boundary of the page mends: they go on up to it, past every box. */
export const boxFaultsElsewhere = (mends: (error: unknown) => boolean): void => void (elsewhere = mends);

let closing = false;
/** Whether what is being closed now is closed for a fault in it, and not by the person: the caret is to stay where they were writing. */
export const closedForFault = (): boolean => closing;
function closeFor(onClose?: () => void) {
  closing = true;
  try {
    onClose?.();
  } finally {
    closing = false;
  }
}

let overPage: () => number = () => 0;
/** Counts the boxes over the page, for a page whose parts open their own (`own` below). */
export const countBoxes = (count: () => number): void => void (overPage = count);

/**
 * Whether what stands in a place now is what stood there: the same kind of box by the same key; none is another than one.
 * Nor is one kept there shut (`open`) the one that failed open, nor that opened again: the search failing once would else
 * not open for a while, with no word of why, and what is typed for it would go into the page.
 */
function sameBox(before: ReactNode, now: ReactNode): boolean {
  if (isValidElement<{ open?: unknown }>(before) && isValidElement<{ open?: unknown }>(now))
    return before.type === now.type && before.key === now.key && Boolean(before.props.open) === Boolean(now.props.open);
  return typeof (before ?? false) === typeof (now ?? false) && isValidElement(before) === isValidElement(now);
}

type ApartProps = {
  onClose?: () => void;
  /** It opens what it draws over the page by itself, or stands there once that is closed: it is drawn anew at once. */
  own?: boolean;
  /** Much of the page is in it: failing again as it is drawn anew, the fault is the page's, and goes on up. */
  pages?: boolean;
  children: ReactNode;
};

type ApartState = {
  error: unknown;
  /** The fault goes on to the boundary above. */
  up: boolean;
  /** The boxes over the page as it failed, still drawn as they were. */
  stood: number;
};

/** One box, or one part that stands there, with a boundary of its own. */
export class Apart extends Component<ApartProps, ApartState> {
  state: ApartState = { error: null, up: false, stood: 0 };
  private failedAt = -Infinity;
  private saidAt = -Infinity;
  private wait = anewAfter;
  /** The times it was drawn anew at once, lately. */
  private atOnce = 0;
  private timer = 0;
  private gone = false;
  /** What was drawn last, or failed as it was. */
  private drawn: ReactNode = null;

  static getDerivedStateFromError(error: unknown) {
    return { error: error ?? new Error("nothing was said of it"), stood: overPage() };
  }

  componentDidCatch(error: unknown) {
    if (elsewhere(error)) return;
    const { onClose, own, pages } = this.props;
    const now = performance.now(), since = now - this.failedAt;
    this.failedAt = now;
    window.clearTimeout(this.timer);
    if (since >= apartAfter) this.atOnce = 0;
    // Failing as it was just drawn anew, it isn't mended by that.
    if (own && since >= anewAfter && this.atOnce < atOnceAtMost) {
      this.atOnce += 1;
      const { stood } = this.state, left = overPage();
      window.queueMicrotask(() => {
        try {
          closeFor(onClose);
        } finally {
          const anew = () => {
            // One that came back as it was closed nothing.
            const now = overPage();
            if (!this.state.error && (now < stood || now <= left)) this.tell(error, true);
            after();
          };
          if (this.gone) this.tell(error, true);
          else this.setState({ error: null }, anew);
        }
      });
      return;
    }
    if (pages) {
      this.setState({ up: true });
      return;
    }
    this.atOnce = atOnceAtMost;
    this.wait = since >= apartAfter ? anewAfter : Math.min(2 * this.wait, anewAtMost);
    this.timer = window.setTimeout(() => this.setState({ error: null }), this.wait);
    if (now - this.saidAt >= saidAgainAfter) {
      this.saidAt = now;
      this.tell(error, Boolean(onClose));
    }
    // Once this drawing is done with: a box's own way to close may draw the page at once.
    window.queueMicrotask(() => {
      try {
        closeFor(onClose);
      } finally {
        after();
      }
    });
  }

  private tell(error: unknown, closed: boolean) {
    const fault = () => say({ closed, reference: newErrorReference(), error });
    if (codeDidNotCome(error)) void anotherBuildServed().then((newer) => newer || fault());
    else fault();
  }

  componentDidUpdate() {
    if (!this.state.error || sameBox(this.drawn, this.props.children)) return;
    window.clearTimeout(this.timer);
    this.failedAt = this.saidAt = -Infinity;
    this.atOnce = 0;
    this.setState({ error: null });
  }

  componentDidMount() {
    this.gone = false;
  }

  componentWillUnmount() {
    this.gone = true;
    window.clearTimeout(this.timer);
  }

  render() {
    const { error, up } = this.state;
    if (error && (up || elsewhere(error))) throw error;
    if (error) return null;
    this.drawn = this.props.children;
    return this.drawn;
  }
}

const apart = (children: ReactNode): ReactNode => Children.map(children, (one) => {
  if (typeof one !== "object" || one === null) return one;
  // A portal is drawn elsewhere, and faults here all the same.
  if (!isValidElement<{ children?: ReactNode; onClose?: () => void; close?: () => void }>(one)) return <Apart>{one}</Apart>;
  return one.type === Fragment ? <Fragment>{apart(one.props.children)}</Fragment> : <Apart onClose={one.props.onClose ?? one.props.close}>{one}</Apart>;
});

/** What is over a page or beside it, each apart. */
export function Boxes({ children }: { children: ReactNode }) {
  return <>{apart(children)}</>;
}
