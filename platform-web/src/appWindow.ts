// The one place a window is drawn over an app's screen: what it may do, what
// it asks for, a credential, letting guests in. Each stands in the browser's
// own dialog, one at a time, with its presses, the whole screen and the
// focus kept the person's (shared-web pressGuard.ts) — a window added later
// has all of it from its first line, and one drawn elsewhere fails the
// build's check (scripts/check-web-app-boundaries.mjs). An app whose window
// was closed with no answer brings no other for a moment, so asking on and
// on keeps no one in front of its windows; what the person presses in the app
// after that is theirs, and what comes of it shows at once.
import { pressedHere } from "@leafen/shared-web/appPress";
import { standsIn, workedInAt } from "@leafen/shared-web/framePresses";
import { guardWindow } from "@leafen/shared-web/pressGuard";
import { appFrame } from "./appPress";
import { failureLine } from "./parts";
import { wordsIn } from "./words";

export type AppWindow = {
  /** The window, for what stands in it. */
  card: HTMLElement;
  /** Closes it; answered, where the person said what it asked for. */
  close: (answered?: boolean) => void;
  /** It asks something else now: its presses wait anew, and its first has the focus. */
  shown: () => void;
};

type Opening = {
  /** Whether the app's screen asks for it, or its person opened it. */
  asked: boolean;
  language: string;
  /** What names the window, for a screen reader. */
  label: string;
  /** Its own name in the page (data-…). */
  name?: Record<string, string>;
  /** Draws what stands in it. */
  draw: (over: AppWindow) => void;
  /** What has the focus as it shows: its way out, so a key held down for the app never answers it, or where it is typed in. */
  first: () => HTMLElement | null | undefined;
};

/** How long after a window closed unanswered the app brings no other: a press made in the window is no press in the app. */
const rest = 5_000;

let standing = false;
let closedAt = -rest;
let line: Promise<unknown> = Promise.resolve();

/** Whether the person pressed something in the app since the last window closed unanswered. */
const pressedSince = () => {
  const frame = appFrame();
  return frame !== null && workedInAt(frame) > closedAt;
};

const rests = () => performance.now() - closedAt < rest && !pressedSince();

/** Whether what an app asks for now has no window: one stands, or one closed unanswered a moment ago and the person pressed nothing in the app since. */
export async function windowBusy(): Promise<boolean> {
  if (standing || !rests()) return standing;
  // Word of a press comes on a way of its own, maybe after what the app asks for by it, and before the frame's answer.
  const frame = appFrame();
  if (frame) await standsIn(frame);
  // By the press alone: the rest it was asked in doesn't end by this wait.
  return standing || !pressedSince();
}

/**
 * Opens a window over the app's screen, once those before it closed; done as
 * it closes. Answers whether it showed: one the app asks for right after
 * another closed unanswered doesn't.
 */
export function openWindow(opening: Opening): Promise<boolean> {
  const shown = line.then(() => (opening.asked && rests() ? false : show(opening)));
  line = shown.catch(() => undefined);
  return shown;
}

/**
 * Has the presses on the app's screen reach it again once a window over it
 * closed: Chrome on Android went on giving them to the page around it, where
 * they did nothing, until something changed how the frame takes them. The
 * change stands a moment: two frames in a row can go by before it is told.
 * There alone: a press made in that moment is lost, and other browsers give
 * them to the screen at once.
 */
function pressedAgain(screen: HTMLElement): void {
  if (!/Android/u.test(navigator.userAgent)) return;
  screen.style.pointerEvents = "none";
  requestAnimationFrame(() => { window.setTimeout(() => { screen.style.pointerEvents = ""; }, 100); });
}

function show({ language, label, name, draw, first }: Opening): Promise<boolean> {
  const card = document.createElement("dialog");
  card.className = "card window";
  Object.assign(card.dataset, name);
  card.setAttribute("aria-label", label);
  const screen = appFrame();
  // An app that goes on taking the keys from the window is let go, and opens anew once its person says so.
  let gone = false, answered = false;
  const guard = guardWindow({ inside: () => [card], waits: true, first, stop: (frame) => {
    gone = true;
    frame.remove();
  } });
  const over: AppWindow = {
    card,
    close: (done = false) => {
      answered = done;
      card.close();
    },
    shown: () => {
      guard.settle();
      first()?.focus();
    },
  };
  standing = true;
  return new Promise((done) => {
    card.addEventListener("close", () => {
      guard.end();
      card.remove();
      standing = false;
      if (!answered) closedAt = performance.now();
      // The press that closed it may have been in a page it framed.
      pressedHere();
      const text = wordsIn(language, "main");
      if (gone) document.getElementById("place")?.replaceChildren(failureLine(text.took_keys, { label: text.again, run: () => location.reload() }));
      else if (screen) {
        pressedAgain(screen);
        screen.focus();
      }
      done(true);
    });
    draw(over);
    document.body.append(card);
    card.showModal();
    first()?.focus();
  });
}
