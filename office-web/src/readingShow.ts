// A deck's slideshow for one who only reads it: a slide at a time over the
// whole screen, drawn by what draws the deck read (the light view's
// pptx-renderer), with no editor to wait for — from the first slide, or the one
// in view. The arrows, Space, Enter, Page Down and a press go on; the arrows
// back, Page Up and Backspace go back; Home and End to the first and the last;
// Escape, or leaving full screen, ends it where the deck was. A slide hidden in
// the file (skipped) is passed over.
import { slidesShown } from "./deckSlides";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";
import { asTheFileReads, vendor } from "./read";
import "./reading-show.css";

export type Viewer = { goToSlide: (index: number) => Promise<void>; slideCount: number; currentSlideIndex: number; presentation?: { width: number; height: number } };
type Renderer = { PptxViewer: { open: (data: Uint8Array, container: HTMLElement, options: object) => Promise<Viewer> }; RECOMMENDED_ZIP_LIMITS: unknown };

/** A deck opened a slide at a time, and the places in it of the slides a show has. */
export type Opened = { viewer: Viewer; shown: number[] };

/** Opens a deck a slide at a time in `stage`, each as large as its room takes; null where `wanted` says it is no more by the time its drawer came. */
export async function openSlides(base: string, bytes: Uint8Array, stage: HTMLElement, wanted: () => boolean): Promise<Opened | null> {
  const { PptxViewer, RECOMMENDED_ZIP_LIMITS } = (await import(/* @vite-ignore */ vendor(base, "pptx-renderer-1.4.0/aiden0z-pptx-renderer.browser.es.js"))) as Renderer;
  if (!wanted()) return null;
  asTheFileReads(stage);
  const shown = await slidesShown(bytes);
  const viewer = await PptxViewer.open(bytes, stage, { zipLimits: RECOMMENDED_ZIP_LIMITS, renderMode: "slide", fitMode: "contain", pdfjs: false });
  if (!wanted()) return null;
  // The drawer fits a slide to the width it has: the width a slide of its shape fills the room's height with, or the room's.
  const { width = 16, height = 9 } = viewer.presentation ?? {};
  stage.style.setProperty("--slide-aspect", String(width / height));
  return { viewer, shown };
}

/** The slide most in view of the deck read, from 0. */
export function slideShown(): number {
  const read = document.querySelector<HTMLElement>(".office-stage > main.pptx:not([hidden])");
  const middle = read ? read.getBoundingClientRect().top + read.clientHeight / 2 : 0;
  const centre = (slide: HTMLElement) => slide.getBoundingClientRect().top + slide.offsetHeight / 2;
  const slides = [...(read?.querySelectorAll<HTMLElement>("[data-slide-index]") ?? [])];
  const nearest = slides.sort((one, other) => Math.abs(centre(one) - middle) - Math.abs(centre(other) - middle))[0];
  return Number(nearest?.dataset.slideIndex ?? 0);
}

/** The keys that go on and back; of the two sideways the one ahead as the screen reads goes on, in Arabic the left. */
const onward = new Set(["ArrowDown", "PageDown", " ", "Enter", "n", "N"]);
const backward = new Set(["ArrowUp", "PageUp", "Backspace", "p", "P"]);
export const goesOn = (key: string): boolean => key === aheadKey() || onward.has(key);
export const goesBack = (key: string): boolean => key === backKey() || backward.has(key);

/** Plays the deck in `bytes` from slide `from`; begun in the press itself, as full screen asks. */
export function playDeck(base: string, bytes: Uint8Array, from: number): void {
  if (document.querySelector(".reading-show")) return;
  const show = Object.assign(document.createElement("div"), { className: "reading-show", tabIndex: -1 });
  show.setAttribute("role", "region");
  const stage = Object.assign(document.createElement("div"), { className: "reading-show-stage" });
  show.append(stage);
  document.body.append(show);
  const before = document.activeElement as HTMLElement | null;
  let viewer: Viewer | null = null;
  // Where the show is among the slides it has.
  let shown: number[] = [];
  let at = 0;
  const end = () => {
    document.removeEventListener("fullscreenchange", left);
    show.remove();
    if (document.fullscreenElement === show) void document.exitFullscreen().catch(() => undefined);
    before?.focus({ preventScroll: true });
  };
  const left = () => document.fullscreenElement !== show && end();
  const go = (to: number) => {
    if (!viewer) return;
    at = Math.max(0, Math.min(shown.length - 1, to));
    if (shown[at] !== viewer.currentSlideIndex) void viewer.goToSlide(shown[at]);
  };
  show.addEventListener("keydown", (event) => {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    if (event.key === "Escape") end();
    else if (goesOn(event.key)) go(at + 1);
    else if (goesBack(event.key)) go(at - 1);
    else if (event.key === "Home") go(0);
    else if (event.key === "End") go(Number.MAX_SAFE_INTEGER);
    else return;
    event.preventDefault();
    event.stopPropagation();
  });
  show.addEventListener("click", () => go(at + 1));
  show.addEventListener("contextmenu", (event) => event.preventDefault());
  show.focus({ preventScroll: true });
  void show.requestFullscreen?.().then(() => document.addEventListener("fullscreenchange", left), () => undefined);
  void (async () => {
    const opened = await openSlides(base, bytes, stage, () => show.isConnected);
    if (!opened) return;
    viewer = opened.viewer;
    // A deck with every slide hidden is shown whole.
    shown = opened.shown.length ? opened.shown : Array.from({ length: viewer.slideCount }, (_, each) => each);
    const first = shown.findIndex((each) => each >= from);
    void viewer.goToSlide(shown[(at = first < 0 ? shown.length - 1 : first)]);
  })().catch(end);
}
