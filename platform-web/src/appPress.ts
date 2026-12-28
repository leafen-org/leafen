// Whether an app's screen may do what takes a press of its person's: one made
// in the app itself (shared-web appPress.ts) — or, once, what they gave it in a
// window it brought. Who says yes to what an app asked has it go on with that,
// and the app's next step is theirs too; a second one, or one some seconds
// later, takes a press of its own. A window closed, a no, and the page that
// asks what an app may do as it opens give it nothing. A press opens one page,
// outside Leafen or of its own, a login's too, and does nothing more then;
// before that it may save files, print and bring a window.
import { mayBePressed, pressedInFrame } from "@leafen/shared-web/appPress";
import { pressStandsMs } from "@leafen/shared-web/framePresses";

let yesAt = Number.NEGATIVE_INFINITY;
// What they gave it before they went elsewhere is over with as they come back to the page the browser kept.
window.addEventListener("pageshow", (event) => { if (event.persisted) yesAt = Number.NEGATIVE_INFINITY; });

/** The app's screen on this page. */
export const appFrame = () => document.querySelector<HTMLIFrameElement>("#place iframe");

/** The person gave the app what it asked for in a window: said yes, or chose. */
export function saidYes(): void {
  yesAt = performance.now();
}

/** Whether they may have pressed in it, by what is known at once (mayBePressed): for what the browser lets be begun only then. */
export const mayBePressedInApp = (): boolean => mayBePressed(appFrame());

/** Takes what the person gave the app in a window, where it carries on still: whoever asks first has it, and no one after. */
export function takesYes(): boolean {
  const carried = performance.now() - yesAt < pressStandsMs;
  yesAt = Number.NEGATIVE_INFINITY;
  return carried;
}

/** Whether the person pressed for what the app asks now. */
export const pressedInApp = async (): Promise<boolean> => (await pressedInFrame(appFrame())) || takesYes();

/** Whether they pressed for a page it asks to open now, which uses their press up; `stood` as pressedInFrame has it. */
export const pressedToOpen = async (stood = false): Promise<boolean> => (await pressedInFrame(appFrame(), { stood, opens: true })) || takesYes();

const noted = new Set<string>();

/**
 * Does what an app asked for as its person presses, opening a page by it where
 * `opens`, or says in the browser's console, once a page, why it wasn't: by a
 * code, for whoever writes the app.
 * It is for what the screen was never answered of, before Leafen 0.10.3, or
 * answered as if its person had closed the window: an app installed since then
 * hears what it did. What came later is refused with its code (not_pressed).
 */
export async function asPressed(code: string, act: () => void, { opens = false } = {}): Promise<boolean> {
  const pressed = await (opens ? pressedToOpen() : pressedInApp());
  if (pressed) act();
  else notPressed(code);
  return pressed;
}

/** Says it in the console alone. */
export function notPressed(code: string): void {
  if (noted.has(code)) return;
  noted.add(code);
  console.warn(`Leafen: ${code}. The app asked for this with no press or key of its person's in its screen a moment ago, so nothing was done (platform-apps.md, "What takes a press").`);
}
