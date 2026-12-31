// A Word document's charts, and its shapes, in the light view (light.js). docx-preview draws a document's pictures and
// leaves the place of what else is drawn in it blank. So each such drawing is given to it as a picture with nothing on
// it, of the drawing's size (standDrawn), and the words stand and the pages end as they will be. The document shows at
// once; then each is drawn out of sight and put wherever the document has that one, going with its page as the pages are
// cut, printing with it, and adding no words to those the page counts as the document's. A chart is a picture then
// (light-doc-charts-drawn.js); a shape is drawn over its clear picture, in a tree of its own that none of the page's
// styles reach (light-doc-shapes.js), its words as sharp as the page's.
import { namesIn, pieceOf } from "./light-doc-floats.js";
import { childOf, relationsOf } from "./light-sheet-parts.js";

const SCHEMAS = "http://schemas.openxmlformats.org/";
const [PICTURE, RELATIONS] = [`${SCHEMAS}drawingml/2006/picture`, `${SCHEMAS}officeDocument/2006/relationships`];
// What is drawn here, of all a document may have: another part's chart or diagram, or a shape, a group or a canvas.
const DRAWN = /<(?:[\w.-]+:)?(?:chart|relIds|wsp|wgp|wpc)\b/u;
const SHAPES = new Set(["relIds", "wsp", "wgp", "wpc"]);
const EMU = 9525;
// One clear point. What is written after its end makes each drawing's another, which a browser doesn't read.
const CLEAR = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAC0lEQVR42mNgAAIAAAUAAen63NgAAAAASUVORK5CYII=";
const clearFor = (nth) => `${atob(CLEAR)}leafen-drawn-${nth}`;

/** Where a part's relationships are. */
export const relsOf = (path) => path.replace(/([^/]+)$/u, "_rels/$1.rels");

const TAG = /<(\/?)(?:[\w.-]+:)?(?:AlternateContent|drawing)\b[^>]*?(\/?)>/gu;
/** XML with each drawing in it, and each round one that comes with another for older programs, as `said(block)` says it; those in one of them, in a shape's words, stay as they are in it. */
function eachDrawing(xml, said) {
  let [out, done, deep, from] = ["", 0, 0, 0];
  for (const { 0: tag, 1: closes, 2: empty, index } of xml.matchAll(TAG)) {
    if (empty) continue;
    if (!closes && (deep += 1) === 1) from = index;
    if (!closes || (deep -= 1)) continue;
    const end = index + tag.length;
    out += xml.slice(done, from) + said(xml.slice(from, end));
    done = end;
  }
  return out + xml.slice(done);
}

const CHOICE = /<((?:[\w.-]+:)?)Choice\b[^>]*\sRequires="(?:(?:wps|wpg|wpc)\s*)+"[^>]*>([^]*)<\/\1Choice>/u;

/**
 * A part of a Word file (its XML, at `path` in `zip`) with each chart, shape and diagram in it a clear picture of its
 * size, which `drawings` is told of: where it is in the file or how it is written there, how large it is, and what it is called.
 */
export async function standDrawn(zip, path, xml, drawings) {
  if (!DRAWN.test(xml)) return xml;
  const relsPath = relsOf(path);
  let rels = (await zip.file(relsPath)?.async("string")) ?? `<Relationships xmlns="${SCHEMAS}package/2006/relationships"></Relationships>`;
  const named = relationsOf({ files: { [relsPath]: { content: new TextEncoder().encode(rels) } } }, path);
  const names = namesIn(xml);
  // How many are in this part. Its own come after those of the parts before it, whose pictures are other files.
  let stood = 0;
  const stand = (written) => {
    const at = pieceOf(written, names)?.firstElementChild;
    const held = childOf(at, "graphic", "graphicData")?.firstElementChild;
    const [size, says] = [childOf(at, "extent"), childOf(at, "docPr")];
    const [wide, tall] = ["cx", "cy"].map((name) => Number(size?.getAttribute(name)));
    const shape = SHAPES.has(held?.localName);
    const part = held?.localName === "chart" ? named.get([...held.attributes].find(({ namespaceURI, localName }) => namespaceURI && localName === "id")?.value)?.path : null;
    // A line is as wide, or as high, as nothing.
    if (!(shape || part) || !(wide >= 0) || !(tall >= 0) || !(shape ? wide + tall : wide * tall) || ["1", "true"].includes(says?.getAttribute("hidden"))) return written;
    const nth = drawings.length + 1;
    const [id, file] = [`rIdLeafenDrawn${nth}`, `media/leafen-drawn-${nth}.png`];
    const own = shape ? { path, written, names } : { part };
    drawings.push({ ...own, wide: wide / EMU, tall: tall / EMU, clear: btoa(clearFor(nth)), says: says?.getAttribute("descr") || says?.getAttribute("title") || "" });
    stood += 1;
    zip.file(`word/${file}`, Uint8Array.from(clearFor(nth), (one) => one.charCodeAt(0)));
    rels = rels.replace(/<\/(\w+:)?Relationships>/u, (end, prefix = "") => `<${prefix}Relationship Id="${id}" Type="${RELATIONS}/image" Target="${file}"/>${end}`);
    const picture = `<a:graphicData xmlns:a="${SCHEMAS}drawingml/2006/main" uri="${PICTURE}"><pic:pic xmlns:pic="${PICTURE}"><pic:nvPicPr><pic:cNvPr id="0" name=""/><pic:cNvPicPr/></pic:nvPicPr>`
      + `<pic:blipFill><a:blip xmlns:r="${RELATIONS}" r:embed="${id}"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`
      + `<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="${wide}" cy="${tall}"/></a:xfrm><a:prstGeom prst="rect"/></pic:spPr></pic:pic></a:graphicData>`;
    return written.replace(/<((?:[\w.-]+:)?)graphicData\b[^]*<\/\1graphicData>/u, () => picture);
  };
  const drawn = eachDrawing(xml, (block) => {
    if (!DRAWN.test(block)) return block;
    if (!/^<(?:[\w.-]+:)?AlternateContent\b/u.test(block)) return stand(block);
    // Of one said in two ways the one drawn here, where it can be; else the other, which docx-preview draws what it can of.
    const [choice, before] = [CHOICE.exec(block)?.[2], stood];
    const said = choice && eachDrawing(choice, (one) => (/^<(?:[\w.-]+:)?drawing\b/u.test(one) ? stand(one) : one));
    return stood > before ? said : block;
  });
  if (stood) zip.file(relsPath, rels);
  return drawn;
}

/** What was drawn of a file, by the file as it was given: drawn again, with its changes settled, it has the same. */
const drawnOf = new WeakMap();

const ALONE = "all: initial; -webkit-print-color-adjust: exact; print-color-adjust: exact";
/** Has a shape drawn over its clear picture, and what in it counts pages (light-doc-boxes.js) say what its page does now. A copy of the picture's page, as a header's on each page, has the place for it and nothing in it. */
function standOver(picture, element) {
  let place = picture.previousElementSibling;
  if (!place?.classList.contains("shape-drawn")) picture.before((place = Object.assign(document.createElement("span"), { className: "shape-drawn" })));
  if (!place.shadowRoot) drawIn(place, element);
  const { countedPage = "", countedPages = "" } = picture.closest("section.docx")?.dataset ?? {};
  for (const number of place.shadowRoot.querySelectorAll("[data-counts]")) number.textContent = number.dataset.counts === "page" ? countedPage : countedPages;
}

function drawIn(place, element) {
  // What the page has its words in reaches no further than the first box, on paper no letters darker than they are, and
  // the reading's direction no further than the second.
  const [none, box] = [ALONE, "position: absolute; inset-inline-start: 0; inset-block-end: 0"].map((style) => Object.assign(document.createElement("div"), { style }));
  none.append(box);
  box.append(Object.assign(element.cloneNode(true), { dir: "ltr" }));
  place.attachShadow({ mode: "open" }).append(none);
}

/**
 * Draws what of a document docx-preview doesn't (`drawings`, as standDrawn tells them; `data` is the file it made them in,
 * `given` the one it was read from), as long as they are `live`, and answers `wear(root)`, which puts those drawn so far
 * where the pages in `root` have them, and `ready`, once all are drawn, or can't be. told() hears of each as it is;
 * series(n) names a series with no name; dress(stage) has the shapes drawn there in its faces.
 */
export function docDrawings(drawings, { data, given, series, live, told, dress }) {
  const drawn = drawnOf.get(given) ?? new Map();
  drawnOf.set(given, drawn);
  const keyOf = ({ part, path, written, wide, tall }) => (part ? `${part} ${wide} ${tall}` : `${path} ${written}`);
  const byClear = new Map(drawings.map((drawing) => [drawing.clear, drawing]));
  const wear = (root) => {
    for (const picture of root.querySelectorAll("img")) {
      // A picture drawn is a long address, and none of these.
      const drawing = picture.src.length < 400 && byClear.get(picture.src.slice(picture.src.indexOf(",") + 1));
      const one = drawing && drawn.get(keyOf(drawing));
      if (drawing && !picture.alt) picture.alt = drawing.says || one?.title || "";
      if (one?.src) picture.src = one.src;
      else if (one) standOver(picture, one.element);
    }
  };
  const drawAll = async () => {
    const wanted = drawings.filter((drawing) => !drawn.has(keyOf(drawing)));
    if (!wanted.length) return;
    const { drawingsDrawn } = await import("./light-doc-charts-drawn.js");
    const { draw, stop } = await drawingsDrawn(data, wanted, series, dress);
    try {
      for (const drawing of wanted) {
        if (!live()) return;
        const one = drawn.get(keyOf(drawing)) ?? (await draw(drawing).catch(() => null));
        if (!one) continue;
        drawn.set(keyOf(drawing), one);
        told();
      }
    } finally {
      stop();
    }
  };
  return { wear, ready: drawAll().catch(() => undefined) };
}
