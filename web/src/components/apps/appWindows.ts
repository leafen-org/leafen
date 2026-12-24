import { windowFromApp } from "@/lib/framesBehind";
import { shutBehindModal } from "@/lib/modalFocus";
import { pressedInFrame } from "./appFramePress";

// The windows Leafen opens at an app's word — an approval, a credential, an
// outside link — open here alone: one at a time, each asked anew and in its
// turn, so what stands in one never changes under the person's press; none
// over a window the person has open on the app; and an app turned down a few
// times running asks no more until they press something in its screen again,
// so asking on and on keeps no one in front of its windows.

/** How many times running an app is turned down before it waits for a press in its screen. */
const MOST_TURNED_DOWN = 3;
/** How long a turned down window counts. */
const TURNED_DOWN_MS = 60_000;

const turnedDown = new Map<string, number[]>();
let line: Promise<unknown> = Promise.resolve();

/** How often a waiting window looks whether the app is in the person's reach again. */
const LOOK_MS = 100;

/** Waits while a window of Leafen's, or a phone's drawer, stands between the person and the app; whether its frame is still there then. */
async function frameInReach(frame: HTMLIFrameElement): Promise<boolean> {
  while (frame.isConnected && shutBehindModal(frame)) await new Promise((later) => window.setTimeout(later, LOOK_MS));
  return frame.isConnected;
}

/**
 * Opens a window an app asks for, in its turn, and answers what came of it;
 * `refused`, with no window, for an app turned down too often or gone by
 * then. A window for a line of Leafen's own menus names no frame: the person
 * chose the line.
 */
export async function askFromApp<Answer>({ app, frame, refused, open, answered }: {
  /** The install that asks. */
  app: string;
  frame?: HTMLIFrameElement | null;
  refused: Answer;
  open: () => Promise<Answer>;
  /** Whether the person gave what it asked for. */
  answered: (answer: Answer) => boolean;
}): Promise<Answer> {
  const asked = performance.now();
  const pressed = frame ? pressedInFrame(frame) : Promise.resolve(true);
  const ask = async () => {
    const times = (turnedDown.get(app) ?? []).filter((at) => performance.now() - at < TURNED_DOWN_MS);
    if (frame && times.length >= MOST_TURNED_DOWN && !((times.at(-1) ?? 0) < asked && await pressed)) return refused;
    windowFromApp();
    const answer = await open();
    if (answered(answer)) turnedDown.delete(app);
    else turnedDown.set(app, [...times, performance.now()].slice(-MOST_TURNED_DOWN));
    return answer;
  };
  for (;;) {
    // Out of the line while it waits to be in reach: another app's window may come meanwhile.
    if (frame && !(await frameInReach(frame))) return refused;
    const turn = line.then(async () => (frame && shutBehindModal(frame) ? null : { answer: await ask() }));
    line = turn.catch(() => undefined);
    const came = await turn;
    if (came) return came.answer;
  }
}
