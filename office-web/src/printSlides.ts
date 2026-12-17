// A deck read on the screen draws each slide as it comes near and lets go of
// those far from it, so a print of what is shown had the first and blank
// sheets after it. To print one, each slide is had drawn in its turn and a
// still copy of it kept, and the copies are what is printed (print.css).

const frame = () => new Promise((next) => window.requestAnimationFrame(next));
/** How long a slide may take to be drawn, in milliseconds: one that can't be is left a blank sheet. */
const drawnWithin = 3_000;

/** Has every slide of the deck read in `root` drawn and printed, the deck left where it was. */
export async function printSlides(root: HTMLElement): Promise<void> {
  const was = root.scrollTop;
  const copies = document.createElement("div");
  copies.className = "print-slides";
  copies.inert = true;
  const count = root.querySelectorAll("[data-slide-index]").length;
  for (let at = 0; at < count; at += 1) {
    const slide = () => root.querySelector<HTMLElement>(`[data-slide-index="${at}"]`);
    slide()?.scrollIntoView({ block: "center" });
    for (const until = performance.now() + drawnWithin; !drawn(slide()) && performance.now() < until; ) await frame();
    const shown = slide()?.querySelector<HTMLElement>(":scope > div");
    if (!shown) continue;
    await Promise.all([...shown.querySelectorAll("img")].map((image) => image.decode().catch(() => undefined)));
    await frame();
    await stopped(shown);
    copies.append(sheetOf(shown));
  }
  root.scrollTop = was;
  document.body.append(copies);
  try {
    window.print();
  } finally {
    copies.remove();
  }
}

/** Whether a slide is there with what is on it, not its place alone. */
const drawn = (slide: HTMLElement | null): boolean => Boolean(slide?.querySelector(":scope > div > *"));

/** Waits till the slide's charts, which grow as they are first drawn, are whole: the same picture twice over. */
async function stopped(shown: HTMLElement): Promise<void> {
  const canvases = [...shown.querySelectorAll("canvas")];
  if (!canvases.length) return;
  const seen = () => canvases.map((canvas) => canvas.toDataURL()).join();
  for (let before = "", until = performance.now() + drawnWithin; performance.now() < until; ) {
    const now = seen();
    if (now === before) return;
    before = now;
    await new Promise((next) => window.setTimeout(next, 150));
  }
}

/** A copy of a slide that is as wide as what it is put on, whatever the window had it at. */
function sheetOf(shown: HTMLElement): SVGSVGElement {
  const space = "http://www.w3.org/2000/svg";
  const [wide, tall] = [String(shown.clientWidth || 1), String(shown.clientHeight || 1)];
  const sheet = document.createElementNS(space, "svg");
  sheet.setAttribute("viewBox", `0 0 ${wide} ${tall}`);
  const place = document.createElementNS(space, "foreignObject");
  place.setAttribute("width", wide);
  place.setAttribute("height", tall);
  place.append(stillOf(shown));
  sheet.append(place);
  return sheet;
}

/** A copy of what is drawn; a canvas' picture, which a copied element lacks, as a picture. */
function stillOf(shown: HTMLElement): HTMLElement {
  const copy = shown.cloneNode(true) as HTMLElement;
  const canvases = shown.querySelectorAll("canvas");
  copy.querySelectorAll("canvas").forEach((canvas, at) => {
    const picture = document.createElement("img");
    picture.style.cssText = canvas.style.cssText;
    try {
      picture.src = canvases[at].toDataURL();
    } catch {
      return;
    }
    canvas.replaceWith(picture);
  });
  return copy;
}
