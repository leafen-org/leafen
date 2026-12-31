// A deck's slides drawn to be printed, for the light view (light.js). On the screen each slide is drawn as it comes near
// and let go of as it goes far, so a print of what is shown had the slides near it and blank sheets for the others.
// These are drawn apart from those, all of them, out of sight, in the faces the deck is shown in: each in a picture as
// wide as the sheet it is on, whatever paper is chosen. What prints them (office-web's readingPaper.ts) has them drawn
// whole first, or at once where a browser's own menu prints with no time given: the pictures of a deck are read out of
// the file ahead for that (picturesAhead), and a pointer that leaves the page for that menu has the slides drawn.

import { chartStill } from "./light-chart-said.js";

const SVG = "http://www.w3.org/2000/svg";
/** How long a slide may take to be whole, in milliseconds: one that can't be is printed as far as it is. */
const WHOLE_WITHIN = 3_000;
/** How much of a deck's pictures is read ahead, in bytes, and what is a picture. */
const AHEAD = 32 * 1024 * 1024;
const PICTURE = /\.(?:png|jpe?g|gif|webp|bmp|svg|tiff?|emf|wmf)$/iu;
/** How long the page is kept from anything else at a time. */
const TURN = 12;
/** How long the slides drawn are kept once nothing prints them: what they are drawn with is let go of then. */
const KEPT = 120_000;

const later = (time = 0) => new Promise((done) => setTimeout(done, time));

/**
 * What prints a deck: `draw(slide, urls, charts)` draws one of the deck's `count` slides, `wide` by `tall`, its pictures'
 * addresses and its charts put in those given, and answers its element and when what comes later is in it;
 * `dress(stage)` has text drawn there wear the deck's faces, and answers what waits till it does.
 */
export function deckPaper({ count, wide, tall, draw, dress }) {
  let stage = null;
  let urls = new Map();
  let sheets = [];
  let drawn = [];
  let dressed = null;
  let timer = 0;
  const hold = () => clearTimeout(timer);
  const drop = () => {
    stage?.remove();
    for (const slide of drawn) slide.dispose();
    for (const url of urls.values()) URL.revokeObjectURL(url);
    [stage, urls, sheets, drawn] = [null, new Map(), [], []];
  };
  const release = () => {
    hold();
    timer = setTimeout(drop, KEPT);
  };

  const place = () => {
    if (stage?.isConnected) return;
    drop();
    stage = document.createElement("div");
    stage.className = "light pptx deck-paper";
    stage.inert = true;
    stage.dir = "ltr";
    stage.style.setProperty("--slide-wide", `${wide}px`);
    document.body.append(stage);
    dressed = dress(stage);
  };

  const sheet = (at) => {
    const paper = document.createElementNS(SVG, "svg");
    // A little under the sheet, its last line left out: a slide as tall, rounded up, would leave a blank one after it.
    paper.setAttribute("viewBox", `0 0 ${wide} ${tall - 1}`);
    const slide = document.createElementNS(SVG, "foreignObject");
    slide.setAttribute("width", String(wide));
    slide.setAttribute("height", String(tall));
    paper.append(slide);
    stage.append(paper);
    const one = draw(at, urls, new Charts());
    if (!one) return Promise.resolve();
    drawn.push(one);
    slide.append(one.element);
    return Promise.race([whole(one), later(WHOLE_WITHIN)]).then(() => still(one.element));
  };

  return {
    /** Every slide drawn whole: its pictures, its charts, its faces. */
    async ready() {
      hold();
      place();
      const mine = stage;
      let from = performance.now();
      for (let at = 0; at < count && mine === stage; at += 1) {
        sheets[at] ??= sheet(at);
        if (performance.now() - from < TURN) continue;
        await later();
        from = performance.now();
      }
      if (mine === stage && !mine.classList.contains("whole")) {
        await Promise.all([Promise.race([dressed(), later(WHOLE_WITHIN)]), ...sheets]);
        mine.classList.add("whole");
      }
      release();
    },
    /** What prints now: every slide, as far as it can be drawn at once. */
    now() {
      hold();
      place();
      for (let at = 0; at < count; at += 1) sheets[at] ??= sheet(at);
      return stage;
    },
    /** Called once the print is over. */
    release,
  };
}

/** Where what draws a slide puts its charts: each is there whole at once, where on the screen it grows. */
class Charts extends Set {
  add(chart) {
    chartStill(chart);
    return super.add(chart);
  }
}

/** Waits till what comes later is in a slide drawn: its pictures read, and its charts, drawn a frame or two after it, the same picture twice over. */
async function whole({ element, ready }) {
  await ready;
  await Promise.all([...element.querySelectorAll("img")].map((image) => image.decode().catch(() => undefined)));
  const charts = [...element.querySelectorAll("canvas")];
  for (let before = ""; charts.length; await later(150)) {
    const now = charts.map((canvas) => canvas.toDataURL()).join();
    if (now === before) return;
    before = now;
  }
}

/** Puts pictures in the place of a slide's charts, which are sharp as they are drawn and no more once they aren't shown. */
function still(element) {
  for (const canvas of element.querySelectorAll("canvas")) {
    const picture = document.createElement("img");
    picture.style.cssText = canvas.style.cssText;
    try {
      picture.src = canvas.toDataURL();
    } catch {
      continue;
    }
    canvas.replaceWith(picture);
  }
}

/**
 * Has a deck's pictures read out of its file (`files`, pptx-renderer's), one at a time while the page has nothing else to do
 * and is `live`: a slide drawn has those read at once, where one still to be read comes after what prints now.
 */
export async function picturesAhead(files, live) {
  const idle = window.requestIdleCallback ?? ((then) => setTimeout(then, 200));
  const paths = new Set([...(files?.entries.values() ?? [])].map(({ path }) => path).filter((path) => PICTURE.test(path)));
  for (const path of paths) {
    await new Promise((done) => idle(done));
    if (!live() || files.loadedBytes > AHEAD) return;
    await files.resolve(path).catch(() => undefined);
  }
}
