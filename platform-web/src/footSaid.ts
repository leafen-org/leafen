// What Leafen says at the foot of an app's page for a while — that an account
// was connected (login.ts), that the app is being made ready (readying.ts) —
// stands under the app's screen, which ends over it, as it ends over the cards
// in the corner (shared-web cardRoom.ts). Laid over the screen, it covered
// what the app itself says at its foot at that same moment, "Link copied"
// under "connected", and on a phone the app's own menu there. Said at once,
// they stand one over the other. A place in a page, whose height is the
// page's to give, grows by it (seat.ts fit).
import { element } from "./parts";

/** The lines' own gap to the tab's foot, and over the highest. */
const GAP = 12, CLEAR = 8;

const foot = element("div", undefined, "foot-said");
let room = 0;
const grew: (() => void)[] = [];
const measure = () => {
  const now = foot.childElementCount > 0 ? foot.offsetHeight + GAP + CLEAR : 0;
  if (now === room) return;
  room = now;
  if (room > 0) document.documentElement.style.setProperty("--foot-said-room", `${room}px`);
  else {
    document.documentElement.style.removeProperty("--foot-said-room");
    foot.remove();
  }
  for (const heard of grew) heard();
};
const sizes = new ResizeObserver(measure);

/** Says a line at the foot of the page, till sayNoMore of it. */
export function sayAtFoot(line: HTMLElement): void {
  if (!foot.isConnected) document.body.append(foot);
  foot.append(line);
  sizes.observe(foot);
  measure();
}

export function sayNoMore(line: HTMLElement): void {
  line.remove();
  measure();
}

/** How much of the page's height the lines take now, and what is told as that changes. */
export const footRoom = () => room;
export const onFootRoom = (heard: () => void) => void grew.push(heard);
