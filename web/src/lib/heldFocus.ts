import { playHeldTypingNow } from "./heldTypingPlayback";
import { takeWordsPutIn } from "./tiptapDomSelection";

/*
 * The focus of the field that holds what is typed (pageTitleFocus.ts) is the focus of the field it is typed for, once
 * that is there and the typing rests in its place (heldInPlace.ts): a new page's, row's or card's name, the search of a
 * window a press opened. Whoever goes by where the focus is — what a window gives it back to — asks here, not the
 * document, which names a field nobody sees, gone a moment on. While what the typing is for is still coming, there is no
 * such field, and the document's answer stands.
 *
 * Told by heldInPlace.ts, and by what waits a frame for its turn (takesHeld). Asked by the windows (overlayLayer.ts: the
 * opener, and what goes in before one opens).
 */
type Place = {
  of: HTMLElement; held: HTMLElement;
  /** What is typed goes into the field now, which has the focus from then on. */
  give(): void;
};
let place: Place | null = null;

/** Says in whose place what is typed rests now; null once it no longer does. */
export function standInPlace(next: Place | null) { place = next; }

/** What has the focus; a field typed in its place, that field. */
export function focusedNow(): Element | null {
  if (typeof document === "undefined") return null;
  const active = document.activeElement;
  return place && active === place.held && place.of.isConnected ? place.of : active;
}

/** A field drawn already whose turn to take what is typed comes a frame on, and what gives it that turn now. */
type Coming = { field: () => Element | null | undefined; take: () => void };
const coming = new Set<Coming>();

/**
 * `take` is what `later` calls once the frame is painted that `field` shows in; a window opening before then has it called
 * first (giveHeldBefore). Gives what calls it off.
 */
export function takesHeld(field: Coming["field"], take: () => void, later: (run: () => void) => () => void): () => void {
  const run = () => { if (coming.delete(own)) { off(); take(); } }, own: Coming = { field, take: run };
  coming.add(own);
  const off = later(run);
  return () => { coming.delete(own); off(); };
}

const holds = (element: Element | null) => element instanceof HTMLElement && element.dataset.newPageTypingHold !== undefined;

/**
 * What is typed for a field outside a window opening now goes into that field first, a syllable an input method still
 * makes with it. A window calls this before it takes the focus or shuts the page under it, whatever opened it — a key, a
 * press, an app's menu, an answer: after that the field can't take the focus, and its words went into the window's own.
 * On a busy computer the field may be drawn and its turn still a frame away: it has it now, and all of what is typed for
 * it with it — put in a letter a turn, as it is where nothing hurries it, the letters after the first went into the
 * window's field, which had the focus by their turn. What is typed for a field in
 * the window itself (`inside`) is typed on in its place. Gives what the window gives the focus back to: `opener`, or the
 * field, where that was only what held its typing.
 */
export function giveHeldBefore(inside: (field: Element) => boolean, opener: HTMLElement | null): HTMLElement | null {
  if (holds(document.activeElement)) for (const one of [...coming]) {
    const field = one.field();
    if (!field?.isConnected || inside(field)) continue;
    one.take();
    playHeldTypingNow();
    takeWordsPutIn();
  }
  if (place && !inside(place.of)) place.give();
  const active = document.activeElement;
  return holds(opener) && active instanceof HTMLElement && active !== document.body && !holds(active) ? active : opener;
}
