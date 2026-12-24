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
import { appleTouchDevice } from "./appleTouch";
import { focusKeptByBrowser, followFramePresses, idles, pressStandsMs, standsIn, workedInAt } from "./framePresses";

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
  const follow = (page: Window) => {
    for (const [kind, listener] of listens) page.addEventListener(kind, listener, { capture: true, passive: true });
  };
  pages.forEach(follow);
  window.addEventListener("pagehide", () => {
    for (const page of pages.slice(1)) for (const [kind, listener] of listens) page.removeEventListener(kind, listener, true);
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

/** Whether a tap in a frame is known to leave the focus there: on an iPhone and an iPad it isn't. */
const tapsFocus = () => !appleTouchDevice();

/**
 * Whether what is known at this very moment lets the last press be one in the
 * frame: none was made on Leafen's page lately, or the frame told of one since.
 * It is for what a browser lets be done only at once, before pressedInFrame
 * can say: after a press on Leafen's page alone nothing is begun by it.
 */
export function mayBePressed(frame: HTMLIFrameElement | null | undefined): boolean {
  return frame != null && !idles(frame) && (performance.now() - ownAt >= pressStandsMs || workedInAt(frame) > ownAt);
}

/** How long what a press brings to this page — the browser's word of it, the focus — may come after what the app asks by it: each comes on a way of its own. */
const lateMs = 500;

/**
 * Whether the person pressed in an app's frame for what it asks now. `stood`
 * says the browser gave its word that a press stands before this page opened a
 * tab by it: a press is used up then, for the page and for the app's frame,
 * whose word is no longer asked. Where the press was made is told as ever.
 */
export async function pressedInFrame(frame: HTMLIFrameElement | null | undefined, stood = false): Promise<boolean> {
  if (!frame) return false;
  // Asked even where its word is used up: what it told of before it answers is in by then.
  const says = await standsIn(frame);
  if (idles(frame)) return false;
  const said = stood || says;
  if (said === false) return false;
  const holds = () => {
    if (!stood && !(navigator.userActivation?.isActive ?? true)) return false;
    const lately = performance.now() - ownAt < pressStandsMs, focused = document.hasFocus() && document.activeElement === frame;
    if (!lately) return said || focused;
    if (!focused && tapsFocus()) return false;
    return (said && workedInAt(frame) > ownAt) || (focused && wentIn(frame));
  };
  for (const from = performance.now(); performance.now() - from < lateMs;) {
    if (holds()) return true;
    await new Promise((done) => setTimeout(done, 10));
  }
  return false;
}

followOwnPresses();
