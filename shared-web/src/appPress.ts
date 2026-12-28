// Whether the person pressed in an app for what it asks now: to open a page,
// keep a file, print, bring a window, change something as a guest. The browser
// tells Leafen's page only that somewhere in it, or in a frame of it, a press
// was made in the last few seconds (navigator.userActivation), and an app that
// asks right after a press on Leafen's own page — the person opened it without
// letting it anything, closed a window it brought, or writes in the document
// around it — would pass for pressed in. So three things are held together:
//   - a press stands for this page, by the browser's word;
//   - Leafen's page was pressed in, or typed in, no later than the app: it
//     keeps the time of its own presses, which no app has a hand in. After
//     one, the focus is in the app's frame, where a press leaves it — who still
//     writes in the document has it there —, and the person's going into the app
//     shows by a press or a key told from there (framePresses.ts), or by their
//     taking the focus into it, where the browser keeps a frame's code from it,
//     as Chrome does (enteredAt). The focus being there says nothing by itself:
//     a window that closed gives it back, by Leafen's page or by the browser.
//     Elsewhere, and where the focus is in the app already, a press in a frame
//     within the app's page, which nothing tells of, counts once Leafen's own is
//     over with;
//   - the app's frame says that a press stands in it, too. Its word takes a yes
//     away and never makes one.
// And a press opens one page: it stands for some seconds, in which an app could
// open page after page by it. A browser has the first tab a page opens use the
// press up; the Leafen app, which opens a page outside in the person's browser,
// doesn't, nor does its web view on a Mac. So it is counted here, whatever
// draws the page (usesUp).
import { appleTouchDevice } from "./appleTouch";
import { focusKeptByBrowser, followFramePresses, framePressed, idles, pressesIn, pressStandsMs, standsIn, standsNoMore, touchedInAt, workedInAt } from "./framePresses";

const never = Number.NEGATIVE_INFINITY;
let ownAt = never;
// When the person last went from Leafen's page into a frame of it, the focus
// with them: the page's window tells that it lost the focus to a frame (blur),
// and no more. A frame that was given the focus — by Leafen's page, or by the
// browser as a dialog closes — is told of itself right after (focusin), and a
// Tab leads there by a key of this page's: neither is the person's going in,
// and then there is none. Nor is it as the browser's own window goes behind
// another and comes back: a frame given the focus meanwhile isn't told of, but
// the page has none then (hasFocus), and a window that comes back may bring the
// focus by the page to the frame that had it (cameAt). So nothing that closes a
// window has to say so.
let enteredAt = never;
// When a page here last got the focus, and how long it may only be passing through.
let cameAt = never;
const passesMs = 1_000;
// The Tab under way, which may lead into a frame.
let tabbing = false;
// When another app's frame, in a page around this one, last told of a press.
let elsewhereAt = never;

/** The pages a press on which counts for this one as well: itself, and those of this very server's around it. */
function pagesHere(): Window[] {
  const pages: Window[] = [window];
  try {
    for (let page: Window = window; page.parent !== page; page = page.parent) {
      if (page.parent.location.origin !== window.location.origin) break;
      pages.push(page.parent);
    }
  } catch {
    // Another origin's page around this one: a press on it doesn't count here.
  }
  return pages;
}

let following = false;

/** Keeps the time of the presses on Leafen's own page from now on. */
export function followOwnPresses(): void {
  if (following || typeof window === "undefined") return;
  following = true;
  followFramePresses();
  const own = (event: Event) => {
    if (!event.isTrusted) return;
    ownAt = performance.now();
    tabbing = event.type === "keydown" && (event as KeyboardEvent).key === "Tab";
  };
  const isFrame = (place: EventTarget | null) => (place as Element | null)?.nodeName === "IFRAME";
  const left = (event: Event) => {
    const page = event.currentTarget as Window;
    if (event.target !== page) return;
    const now = performance.now(), goesIn = isFrame(page.document.activeElement) && page.document.hasFocus() && !tabbing && now - cameAt > passesMs;
    // One that comes so soon after another may be the frame's code, which the browser lets take the focus for a while after a press in it.
    enteredAt = goesIn && now - enteredAt > pressStandsMs ? now : never;
    tabbing = false;
  };
  const came = (event: Event) => {
    if (event.target === event.currentTarget) cameAt = performance.now();
  };
  const given = (event: Event) => {
    if (isFrame(event.target)) enteredAt = never;
    tabbing = false;
  };
  // Seen first, before anything on the page can stop it.
  const pages = pagesHere(), listens = [["pointerdown", own], ["keydown", own], ["click", own], ["focus", came], ["blur", left], ["focusin", given]] as const;
  // The frame of a page around that leads here tells of the presses of this page's own app.
  const elsewhere = (event: Event) => {
    if (!pages.some((page) => page !== page.parent && page.frameElement === (event as CustomEvent).detail)) elsewhereAt = performance.now();
  };
  const follow = (page: Window) => {
    for (const [kind, listener] of listens) page.addEventListener(kind, listener, { capture: true, passive: true });
    if (page !== window) page.addEventListener(framePressed, elsewhere);
  };
  pages.forEach(follow);
  window.addEventListener("pagehide", () => {
    for (const page of pages.slice(1)) {
      for (const [kind, listener] of listens) page.removeEventListener(kind, listener, true);
      page.removeEventListener(framePressed, elsewhere);
    }
  });
  // Shown again as the browser kept it, the page follows the ones around it as before; the focus it has back is no one's going in.
  window.addEventListener("pageshow", (event) => {
    if (!event.persisted) return;
    pages.slice(1).forEach(follow);
    enteredAt = never;
    cameAt = performance.now();
  }, true);
}

/** Whether the person went into a frame since they last pressed on Leafen's page, and not its code after an earlier press of theirs in it. */
const wentIn = (frame: HTMLIFrameElement) => focusKeptByBrowser() && enteredAt > ownAt && enteredAt - workedInAt(frame) > pressStandsMs;

/** Counts what was just done as a press on this page: in a page of Leafen's own that it framed, say, which tells it nothing. */
export function pressedHere(): void {
  ownAt = performance.now();
}

/**
 * Whether the focus is in the app's frame. Firefox has a page within another
 * tell that it isn't there once it is in a frame of that page's own, as in an
 * app's block, where only the page at the top tells that it is: then each page
 * up to that one must have the focus on the way to the frame. One whose own
 * field, or another of its frames, has it breaks the way.
 */
function focusedIn(frame: HTMLIFrameElement): boolean {
  let on: Element | null = frame;
  for (const page of pagesHere()) {
    if (page.document.activeElement !== on) return false;
    if (page.document.hasFocus()) return true;
    on = page.frameElement;
  }
  return false;
}

/** Whether a tap in a frame is known to leave the focus there: on an iPhone and an iPad it isn't. */
const tapsFocus = () => !appleTouchDevice();

/**
 * Whether what is known at this very moment lets the last press be one in the
 * frame: none was made on Leafen's page lately, or the frame told of one since.
 * It is for what a browser lets be done only at once, before pressedInFrame
 * can say: after a press on Leafen's page alone, or in another app's frame,
 * nothing is begun by it.
 */
export function mayBePressed(frame: HTMLIFrameElement | null | undefined): boolean {
  return frame != null && !idles(frame) && !usedUp(frame) && (workedLately(frame) ? workedInAt(frame) > ownAt : !since(ownAt) && (focusedIn(frame) || !since(elsewhereAt)));
}

/** Whether a press made then stands still. */
const since = (at: number) => performance.now() - at < pressStandsMs;

/** Whether the frame told of a press or a key in it that stands still. */
const workedLately = (frame: HTMLIFrameElement) => since(workedInAt(frame));

/** How long what a press brings to this page — the browser's word of it, the focus — may come after what the app asks by it: each comes on a way of its own. */
const lateMs = 500;

/** By which press a frame's app last opened a page, and when; over once the frame said that none stands any more. */
const opened = new WeakMap<HTMLIFrameElement, { press: number; at: number; over: boolean }>();
/** How soon after it that is asked: a browser has a tab opened use the press up, so one that stands then was made since. */
const usedMs = [100, 500];

/**
 * Has what an app asked for at `asked` use up its person's presses till then:
 * the last of those told of, or, where word of it comes after what is asked by
 * it, the first after. A press in a frame within the app's, which nothing tells
 * of, is used up with them.
 */
function usesUp(frame: HTMLIFrameElement, asked: number): void {
  const before = opened.get(frame)?.press ?? never, fresh = pressesIn(frame).filter((at) => at > before && asked - at < pressStandsMs);
  const by = { press: fresh.filter((at) => at <= asked).at(-1) ?? fresh[0] ?? asked, at: performance.now(), over: false };
  opened.set(frame, by);
  for (const later of usedMs) setTimeout(() => void standsNoMore(frame).then((over) => { by.over ||= over; }), later);
}

/**
 * Whether what may stand in a frame has opened a page already: no press was
 * told of since, and the browser may let the one before stand still. One in a
 * frame within the app's, which isn't told of, counts again once that is over,
 * where the app's own tells of nothing since: a key held on, or one that asks
 * for nothing, may have the browser let one stand again.
 */
function usedUp(frame: HTMLIFrameElement): boolean {
  const by = opened.get(frame);
  if (!by || by.over && touchedInAt(frame) <= by.at || pressesIn(frame).some((at) => at > by.press)) return false;
  return performance.now() - Math.max(by.at, touchedInAt(frame)) < pressStandsMs + lateMs;
}

/**
 * Whether the person pressed in an app's frame for what it asks now, and, where
 * that opens a page (`opens`), uses the press up by it: nothing more is done by
 * that one. `stood` says the browser gave its word that a press stands before
 * this page opened a tab by it: a press is used up then, for the page and for
 * the app's frame, whose word is no longer asked. Where the press was made is
 * told as ever.
 */
export async function pressedInFrame(frame: HTMLIFrameElement | null | undefined, { stood = false, opens = false } = {}): Promise<boolean> {
  if (!frame) return false;
  const asked = performance.now();
  // Asked even where its word is used up: what it told of before it answers is in by then.
  const says = await standsIn(frame);
  if (idles(frame)) return false;
  const said = stood || says;
  if (said === false) return false;
  const holds = () => {
    // Told of while it waits, too: a key that asks for nothing may have the browser's word go on past the press before it.
    if (idles(frame) || usedUp(frame)) return false;
    if (!stood && !(navigator.userActivation?.isActive ?? true)) return false;
    const focused = focusedIn(frame);
    // The tab opened by the press used it up, and the app's frame says that none stands: what it told of has its word then, or the focus a press leaves in it.
    if (!since(ownAt)) return stood ? workedLately(frame) || focused || (!tapsFocus() && !since(elsewhereAt)) : said || focused;
    if (!focused && tapsFocus()) return false;
    return (said && workedInAt(frame) > ownAt) || (focused && wentIn(frame));
  };
  for (const from = performance.now(); performance.now() - from < lateMs;) {
    if (holds()) {
      if (opens) usesUp(frame, asked);
      return true;
    }
    await new Promise((done) => setTimeout(done, 10));
  }
  return false;
}

followOwnPresses();
