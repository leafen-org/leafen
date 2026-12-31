// What stands over a sheet's cells — a chart, a shape, a text box, a picture that is more than the picture —, drawn, and
// a document's charts and shapes (light-doc-charts.js): each is made a slide of its own size and drawn by what draws a deck's
// (light-deck.js), which a file with none of them loads nothing of. A sheet's drawing says them as a deck's slide does,
// but where each stands (light-sheet-drawing.js).
import { deckOfParts } from "./light-deck.js";
import { script } from "./light-ready.js";
import { standInFrame } from "./light-sheet-chart.js";
import { childOf, partBytes, relationsOf, xmlOf } from "./light-sheet-parts.js";

const EMU = 9525;
const SCHEMAS = "http://schemas.openxmlformats.org/";
const [MAIN, DECK, RELATIONS] = [`${SCHEMAS}drawingml/2006/main`, `${SCHEMAS}presentationml/2006/main`, `${SCHEMAS}officeDocument/2006/relationships`];
const opened = `xmlns:a="${MAIN}" xmlns:p="${DECK}" xmlns:r="${RELATIONS}"`;
const colors = "bg1=\"lt1\" tx1=\"dk1\" bg2=\"lt2\" tx2=\"dk2\" accent1=\"accent1\" accent2=\"accent2\" accent3=\"accent3\" accent4=\"accent4\" accent5=\"accent5\" accent6=\"accent6\" hlink=\"hlink\" folHlink=\"folHlink\"";
const relationship = (id, kind, target, outside) => `<Relationship Id="${id}" Type="${RELATIONS}/${kind}" Target="${target.replace(/&/gu, "&amp;").replace(/"/gu, "&quot;").replace(/</gu, "&lt;")}"${outside ? " TargetMode=\"External\"" : ""}/>`;
const relationships = (each) => `<Relationships xmlns="${SCHEMAS}package/2006/relationships">${each.join("")}</Relationships>`;
/** Where a workbook's part, or a document's, stands in the deck. */
const inDeck = (path) => path.replace(/^(?:xl|word)\//u, "ppt/");

/** A deck of one slide with nothing on it, in the file's theme. */
function bareDeck(theme) {
  const tree = "<p:cSld><p:spTree/></p:cSld>";
  return {
    contentTypes: "",
    // Letters a shape says no size of are a sheet's 11 points.
    presentation: `<p:presentation ${opened}><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst><p:sldSz cx="${EMU}" cy="${EMU}"/><p:defaultTextStyle><a:lvl1pPr><a:defRPr sz="1100"/></a:lvl1pPr></p:defaultTextStyle></p:presentation>`,
    presentationRels: relationships([relationship("rId1", "slide", "slides/slide1.xml")]),
    slides: new Map(), slideRels: new Map(),
    slideLayouts: new Map([["ppt/slideLayouts/slideLayout1.xml", `<p:sldLayout ${opened}>${tree}</p:sldLayout>`]]),
    slideLayoutRels: new Map([["ppt/slideLayouts/_rels/slideLayout1.xml.rels", relationships([relationship("rId1", "slideMaster", "../slideMasters/slideMaster1.xml")])]]),
    slideMasters: new Map([["ppt/slideMasters/slideMaster1.xml", `<p:sldMaster ${opened}>${tree}<p:clrMap ${colors}/></p:sldMaster>`]]),
    slideMasterRels: new Map([["ppt/slideMasters/_rels/slideMaster1.xml.rels", relationships([relationship("rId1", "theme", "../theme/theme1.xml")])]]),
    themes: new Map(theme ? [["ppt/theme/theme1.xml", theme]] : []), themeOverrides: new Map(),
    media: new Map(), fonts: new Map(), charts: new Map(), chartRels: new Map(), chartStyles: new Map(), chartColors: new Map(), diagramDrawings: new Map(),
  };
}

const textOf = (book, path) => {
  const bytes = partBytes(book, path);
  return bytes ? new TextDecoder().decode(bytes) : null;
};

/** One thing's element as a slide holds it, at the slide's corner and as large as it (`wide` by `tall` pixels). */
function asSlide(element, wide, tall) {
  const piece = element.cloneNode(true);
  const properties = childOf(piece, "spPr") ?? childOf(piece, "grpSpPr");
  let frame = childOf(properties ?? piece, "xfrm");
  if (!frame) {
    frame = piece.ownerDocument.createElementNS(MAIN, "a:xfrm");
    (properties ?? piece).prepend(frame);
  }
  for (const [name, one, other, [x, y]] of [["ext", "cx", "cy", [wide, tall]], ["off", "x", "y", [0, 0]]]) {
    let said = childOf(frame, name);
    if (!said) frame.prepend((said = piece.ownerDocument.createElementNS(MAIN, `a:${name}`)));
    said.setAttribute(one, String(Math.round(x * EMU)));
    said.setAttribute(other, String(Math.round(y * EMU)));
  }
  return `<p:sld ${opened}><p:cSld><p:spTree>${new XMLSerializer().serializeToString(piece)}</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`;
}

/**
 * What draws the things of a sheet's drawing, or a document's (the part at `path`): given one's element and size, its
 * drawing — { element, ready, dispose, charts }. `said` gives a chart's part, its root element, as it is to be drawn, in text.
 * `pictures` has addresses of the pictures, by their paths in the deck, that stay good once the drawing is disposed of.
 */
export function pieceDrawer(book, path, said) {
  const relations = relationsOf(book, path);
  const theme = textOf(book, Object.keys(book.files ?? {}).find((name) => /^(?:xl|word)\/theme\/theme[^/]*\.xml$/iu.test(name)));
  const rels = relationships([relationship("leafenLayout", "slideLayout", "../slideLayouts/slideLayout1.xml"),
    ...[...relations].map(([id, { kind, path: part, to }]) => relationship(id, kind, to ?? `/${inDeck(part)}`, to !== undefined))]);
  return async (element, wide, tall, pictures) => {
    await script("jszip-3.10.2/jszip.min.js");
    const parts = bareDeck(theme);
    let charted = null;
    parts.slides.set("ppt/slides/slide1.xml", asSlide(element, wide, tall));
    parts.slideRels.set("ppt/slides/_rels/slide1.xml.rels", rels);
    const names = new Set([...element.getElementsByTagName("*")].flatMap((one) => [...one.attributes].filter(({ namespaceURI }) => namespaceURI === RELATIONS).map(({ value }) => value)));
    for (const id of names) {
      const { kind, path: part } = relations.get(id) ?? {};
      if (kind === "image") parts.media.set(inDeck(part), partBytes(book, part) ?? new Uint8Array());
      else if (kind === "chart") {
        const root = xmlOf(book, part);
        if (!root) throw new Error("the chart can't be read");
        charted = root;
        parts.charts.set(inDeck(part), said(root));
        for (const [, { kind: of, path: beside }] of relationsOf(book, part)) {
          const [to, words] = [{ chartStyle: parts.chartStyles, chartColorStyle: parts.chartColors, themeOverride: parts.themeOverrides }[of], beside && textOf(book, beside)];
          if (to && words) to.set(inDeck(beside), words);
          if (of === "image" && beside) parts.media.set(inDeck(beside), partBytes(book, beside) ?? new Uint8Array());
        }
        const beside = part.replace(/([^/]+)$/u, "_rels/$1.rels");
        const words = textOf(book, beside);
        if (words) parts.chartRels.set(inDeck(beside), words.replace(/Target="\/(?:xl|word)\//gu, "Target=\"/ppt/"));
      } else if (/^diagram/u.test(kind ?? "") && part) parts.diagramDrawings.set(inDeck(part), textOf(book, part) ?? "");
    }
    // A diagram's drawing is named by the sheet's drawing, not by the diagram.
    if (parts.diagramDrawings.size) for (const [, { kind, path: part }] of relations) if (kind === "diagramDrawing") parts.diagramDrawings.set(inDeck(part), textOf(book, part) ?? "");
    const drawing = (await deckOfParts(parts))(0, wide, tall, pictures);
    Object.assign(drawing.element.style, { overflow: "visible", background: "none" });
    if (charted) drawing.ready = drawing.ready.then(() => drawing.charts.forEach((one) => standInFrame(one, charted, wide, tall)));
    return drawing;
  };
}
