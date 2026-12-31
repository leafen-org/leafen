// A deck opened to be drawn, for everything that draws one to read it: the light view (light.js), its slides printed
// (light-deck-paper.js), the drive's presenting (preview.js) and the office's slideshow, its decks published to the web
// and its small slides (office-web's read.ts). pptx-renderer (vendor/) draws them all, and what it is told here holds
// for each, however often a slide is drawn again: a cropped picture stands as what it shows (light-crops.js), and text is
// as the editor has it, in its fonts (light-deck-faces.js), of its size (light-deck-boxes.js), and with its lines
// (light-deck-words.js); and a chart says what it says as the editor has it (light-chart-said.js).
import { script } from "./light-ready.js";
import { keepHangulFace } from "./light-hangul.js";
import { wearEditorFonts, wearKeptFirst } from "./light-fonts.js";
import { DeckCharts, chartSaid } from "./light-chart-said.js";
import { picturesAsShown } from "./light-crops.js";
import { boxesSaid, tablesWhole } from "./light-deck-boxes.js";
import { sayMarks, themeFaces } from "./light-deck-faces.js";
import { holdDeckWords } from "./light-deck-words.js";

const drawer = new URL("./vendor/pptx-renderer-1.4.0/aiden0z-pptx-renderer.browser.es.js", import.meta.url).href;

/** Where text drawn wears the editor's faces: `fonts` is true where the Office Editor's package has this file, else the address of that package's files, or nothing for the computer's own. */
const wearsIn = (root, fonts, bytes) => fonts && void wearEditorFonts(root, typeof fonts === "string" ? fonts : undefined, undefined, { kind: "pptx", bytes });

/** Has a deck's parts say what they say as the editor has it, and answers what each slide drawn of them is given then. */
function saysAsEditor(parts) {
  // What its boxes say, in the words its drawer keeps.
  for (const each of [parts.slides, parts.slideLayouts, parts.slideMasters]) for (const [path, xml] of each) each.set(path, boxesSaid(xml, { slide: each === parts.slides }));
  for (const [path, xml] of parts.charts) parts.charts.set(path, chartSaid(xml));
  const faced = themeFaces(parts.themes);
  return (slide) => {
    tablesWhole(slide);
    holdDeckWords(slide);
    sayMarks(slide);
    faced(slide);
  };
}

/**
 * A deck made of parts there is no file of, as a sheet's drawing is drawn (light-sheet-pieces.js): answers what draws a
 * slide of it, `wide` by `tall` pixels, with its `charts` once it is ready; its pictures by the addresses in `pictures`,
 * by their paths. What can't be drawn throws; a picture kept elsewhere isn't asked for.
 */
export async function deckOfParts(parts) {
  const { buildPresentation, renderSlide } = await import(drawer);
  const drawn = saysAsEditor(parts);
  const deck = buildPresentation(parts);
  return (at, wide, tall, pictures) => {
    const chartInstances = new Set();
    let failed = null;
    const one = renderSlide({ ...deck, width: wide, height: tall }, deck.slides[at], {
      pdfjs: false, externalMedia: "block", mediaUrlCache: pictures, chartInstances, onNodeError: (_, error) => (failed ??= error),
    });
    if (failed) {
      one.dispose();
      throw failed;
    }
    drawn(one.element);
    return Object.assign(one, { charts: chartInstances });
  };
}

/**
 * Opens a deck in `stage`, its slides one under another or, with `slide`, one at a time. `lazy` reads each slide and its
 * pictures as it is drawn; what else is asked for goes to pptx-renderer. Answers its viewer, with what draws a slide
 * apart from it: `draw(at, urls, charts)`, as light-deck-paper.js asks; and `wear(root)`, which has slides drawn in
 * another place (the small ones) wear the deck's faces, from then on.
 */
export async function openDeck(given, stage, { slide = false, lazy = true, list, fonts = false, ...asked } = {}) {
  const [{ PptxViewer, RECOMMENDED_ZIP_LIMITS, buildPresentation, parseZip, parseZipLazyMedia, renderSlide }] = await Promise.all([import(drawer), script("jszip-3.10.2/jszip.min.js")]);
  const bytes = await picturesAsShown(given, "pptx");
  const parts = await (lazy ? parseZipLazyMedia : parseZip)(bytes, RECOMMENDED_ZIP_LIMITS);
  const drawn = saysAsEditor(parts);
  const deck = buildPresentation(parts, { lazySlides: lazy });
  const viewer = new PptxViewer(stage, { zipLimits: RECOMMENDED_ZIP_LIMITS, pdfjs: false, fitMode: "contain", ...asked });
  // Told before any other hears of the slide, and as it is drawn: what fits its text to its box measures it again after.
  viewer.on("sliderendered", ({ detail }) => drawn(detail.element));
  viewer.chartInstances = new DeckCharts();
  viewer.load(deck);
  await (slide ? viewer.renderSlide(0) : viewer.renderList(list));
  const draw = (at, mediaUrlCache, chartInstances) => {
    const one = renderSlide(deck, deck.slides[at], { mediaUrlCache, chartInstances: new DeckCharts(chartInstances), pdfjs: false });
    if (one) drawn(one.element);
    return one;
  };
  const wearing = new WeakSet();
  const wear = (root) => {
    if (wearing.has(root)) return;
    wearing.add(root);
    keepHangulFace(root, { serifs: true });
    wearsIn(root, fonts, given);
  };
  return { viewer, draw, wear };
}

/**
 * Opens a deck a slide at a time in `stage`, each as large as the stage is wide, its text in the editor's faces. A slide
 * is seen once its text wears those this browser keeps: at once where the slides before had them, and else a moment
 * later, not first in the computer's own. `dressed()` waits for that of the slide drawn last.
 */
export async function openSlides(given, stage, { fonts = false, ...asked } = {}) {
  const seen = stage.style.visibility;
  let last = Promise.resolve();
  const dress = () => {
    stage.style.visibility = "hidden";
    // The slide is put in the stage once all who are told it is drawn have heard.
    const mine = Promise.resolve().then(() => wearKeptFirst(stage)).then(() => {
      if (last === mine) stage.style.visibility = seen;
    });
    last = mine;
  };
  keepHangulFace(stage, { serifs: true });
  wearsIn(stage, fonts, given);
  const { viewer } = await openDeck(given, stage, { slide: true, ...asked, onSlideRendered: dress });
  await last;
  return { viewer, dressed: () => last };
}
