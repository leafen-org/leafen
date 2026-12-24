// A presentation published to the web, played a slide at a time: the slide as large as its room takes, under it a
// bar 29 high — back, play or stop, on, which slide it is with a list to go to another, and the whole screen. Its
// address says how it plays, as the publish window makes it (PublishWindow.tsx): `start` as the page opens,
// `delayms` between one slide and the next, `loop` from the first again after the last. A press on the slide goes
// on too, and the keys a slideshow takes.
import { t } from "./i18n";
import { goesBack, goesOn, openSlides } from "./readingShow";
import { Said } from "./refusals";
import "./published-deck.css";

/** How long a slide stays while the deck plays, where the address says nothing. */
export const usualDelay = 3000;
export type Playing = { start: boolean; loop: boolean; delay: number };

/** How a published deck's address has it play. */
export function playingOf(search: string): Playing {
  const asked = new URLSearchParams(search);
  const delay = Number(asked.get("delayms"));
  return { start: asked.get("start") === "true", loop: asked.get("loop") === "true", delay: Number.isFinite(delay) && delay >= 1000 ? Math.min(delay, 3_600_000) : usualDelay };
}

// Its glyph names one that points along the reading direction, which turns over with the screen (readingSides.css).
const mark = (path: string, glyph = "") => `<svg${glyph && ` data-leafen-icon-glyph="${glyph}"`} viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true"><path d="${path}"/></svg>`;
const marks = {
  back: mark("M15.4 7.4 14 6l-6 6 6 6 1.4-1.4L10.8 12z", "caret-left"), on: mark("M8.6 16.6 13.2 12 8.6 7.4 10 6l6 6-6 6z", "caret-right"),
  play: mark("M8 5v14l11-7z"), stop: mark("M6 19h4V5H6zM14 5v14h4V5z"), whole: mark("M5 5h6v2H7v4H5zM13 5h6v6h-2V7h-4zM5 13h2v4h4v2H5zM17 13h2v6h-6v-2h4z"),
};

/** Draws the player in `into`, from slide `from` (0 the first); settles once its first slide is drawn. */
export async function playPublished(base: string, bytes: Uint8Array, into: HTMLElement, { start, loop, delay }: Playing, from = 0): Promise<void> {
  // The slide's own box within the room left over the bar, as large as a slide of its shape may be in it.
  const room = Object.assign(document.createElement("div"), { className: "deck-room" });
  const stage = Object.assign(document.createElement("div"), { className: "deck-stage" });
  room.append(stage);
  const bar = Object.assign(document.createElement("div"), { className: "deck-bar" });
  bar.setAttribute("role", "toolbar");
  bar.setAttribute("aria-label", t("published.player"));
  const button = (name: string, picture: string, act: () => void) => {
    const made = Object.assign(document.createElement("button"), { type: "button", innerHTML: picture, title: name });
    made.setAttribute("aria-label", name);
    made.addEventListener("click", act);
    return made;
  };
  const list = document.createElement("select");
  list.setAttribute("aria-label", t("published.slide"));
  into.tabIndex = 0;
  into.setAttribute("role", "region");
  into.setAttribute("aria-label", t("published.player"));
  let timer = 0;
  let playing = false;
  let at = -1;
  into.replaceChildren(room, bar);
  const opened = await openSlides(base, bytes, stage, () => true);
  if (!opened) return;
  // Counted, and gone through, by the slides a show has: one hidden in the file isn't published.
  const { viewer, shown } = opened;
  const count = shown.length;
  if (!count) throw new Said(t("published.noSlides"));
  const go = (to: number) => {
    const next = Math.max(0, Math.min(count - 1, to));
    if (next !== at) void viewer.goToSlide(shown[(at = next)]);
    into.dataset.slide = String(at);
    list.value = String(at);
    // Greyed and still there for the keys: a button turned off under them takes them away from the whole player.
    back.setAttribute("aria-disabled", String(at === 0));
    // The last goes on to the first again where the deck is to.
    on.setAttribute("aria-disabled", String(at === count - 1 && !loop));
    if (playing) wait();
  };
  const play = (now: boolean) => {
    playing = now;
    run.innerHTML = now ? marks.stop : marks.play;
    run.title = t(now ? "published.pause" : "published.play");
    run.setAttribute("aria-label", run.title);
    window.clearTimeout(timer);
    if (now) wait();
  };
  const forward = () => (at < count - 1 ? go(at + 1) : loop && count > 1 ? go(0) : play(false));
  const wait = () => {
    window.clearTimeout(timer);
    // A page gone, or a version drawn in this one's place, plays no more.
    timer = window.setTimeout(() => into.isConnected && forward(), delay);
  };
  const back = button(t("published.back"), marks.back, () => go(at - 1));
  const run = button(t("published.play"), marks.play, () => {
    // Played from the last, it starts over.
    if (!playing && at === count - 1 && !loop) go(0);
    play(!playing);
  });
  const on = button(t("published.on"), marks.on, forward);
  const whole = button(t("published.whole"), marks.whole, () => void (document.fullscreenElement ? document.exitFullscreen() : into.requestFullscreen?.())?.catch(() => undefined));
  for (let n = 0; n < count; n++) list.append(new Option(t("published.slideOf", { at: n + 1, count }), String(n)));
  list.addEventListener("change", () => go(Number(list.value)));
  bar.append(back, run, on, list, whole);
  room.addEventListener("click", forward);
  // Drawn again at its size as the window or the whole screen gives it another room.
  let wide = stage.clientWidth;
  new ResizeObserver(() => {
    if (stage.clientWidth === wide || at < 0) return;
    wide = stage.clientWidth;
    void viewer.goToSlide(shown[at]);
  }).observe(stage);
  into.addEventListener("keydown", (event) => {
    if (event.metaKey || event.ctrlKey || event.altKey || event.target instanceof HTMLSelectElement) return;
    const pressed = event.target instanceof HTMLButtonElement && (event.key === " " || event.key === "Enter");
    if (pressed) return;
    if (goesOn(event.key)) forward();
    else if (goesBack(event.key)) go(at - 1);
    else if (event.key === "Home") go(0);
    else if (event.key === "End") go(count - 1);
    else return;
    event.preventDefault();
  });
  go(from);
  if (start) play(true);
}
