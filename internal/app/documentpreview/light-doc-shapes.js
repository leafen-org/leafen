// The shapes of a Word document in the light view (light-doc-charts.js) — one with its words, a text box, a line, a group
// or a canvas of them, a diagram —, each drawn as a deck's by what draws a deck's (light-sheet-pieces.js). A document says
// them in elements of its own names, but all that is drawn of one is said as in a deck, except its words
// (light-doc-words.js). docx-preview draws none of it, or a bare box where the file has the shape for older programs too.
import { nothingHeld, standHeld } from "./light-doc-boxes.js";
import { pieceOf } from "./light-doc-floats.js";
import { made, wordLists, wordStyles, wordsSaid } from "./light-doc-words.js";
import { linesAhead } from "./light-fonts.js";
import { linesFromRunFonts, spaceShapeLines } from "./light-lines.js";
import { chartAsKept } from "./light-sheet-chart.js";
import { childOf, childrenOf, partBytes, relationsOf, xmlOf } from "./light-sheet-parts.js";
import { pieceDrawer } from "./light-sheet-pieces.js";
import { laidOutAsOlder } from "./light-table-look.js";

const SCHEMAS = "http://schemas.openxmlformats.org/";
const [RELATIONS, DIAGRAM] = [`${SCHEMAS}officeDocument/2006/relationships`, `${SCHEMAS}drawingml/2006/diagram`];
const EMU = 9525;
/** What another program than Word may not draw comes with what it draws in its place: these are drawn here. */
const KNOWN = new Set(["wps", "wpg", "wpc"]);
const known = (choice) => (choice.getAttribute("Requires") ?? "").split(/\s+/u).every((need) => KNOWN.has(need));
const PICTURES = { png: "png", jpg: "jpeg", jpeg: "jpeg", gif: "gif", svg: "svg+xml", webp: "webp", bmp: "bmp" };

/** An element of a deck that says what one of the document's does, in the same words. */
function as(doc, name, element, ...left) {
  const attributes = Object.fromEntries([...(element?.attributes ?? [])].filter(({ prefix, name: called }) => !prefix && called !== "xmlns").map((one) => [one.name, one.value]));
  return made(doc, name, attributes, ...[...(element?.children ?? [])].filter(({ localName }) => !left.includes(localName)).map((child) => child.cloneNode(true)));
}
const nameless = (doc, name, own) => made(doc, name, {}, made(doc, "p:cNvPr", { id: 2, name: "" }), own, made(doc, "p:nvPr"));
const framed = (doc, frame, graphic) => made(doc, "p:graphicFrame", {}, nameless(doc, "p:nvGraphicFramePr", made(doc, "p:cNvGraphicFramePr")), as(doc, "p:xfrm", frame), graphic);
const grouped = (doc, looks, children) => made(doc, "p:grpSp", {}, nameless(doc, "p:nvGrpSpPr", made(doc, "p:cNvGrpSpPr")), looks, ...children);

/** How the paragraphs `said` stand in a shape. One that fits its words is as large as the file says: its editor fitted it. The words of another go no further than it does. */
function boxOf(doc, given, said) {
  const box = as(doc, "a:bodyPr", given, "spAutoFit", "normAutofit", "noAutofit");
  if (!childOf(given, "spAutoFit")) box.setAttribute("vertOverflow", "clip");
  // A deck has no space over the first paragraph of a box, and a document has.
  const over = Number(childOf(said[0], "pPr", "spcBef", "spcPts")?.getAttribute("val")) * 127;
  if (over) box.setAttribute("tIns", String(Number(box.getAttribute("tIns") ?? 45_720) + over));
  return box;
}

/** A shape, or one in a group, as a deck's; null for one there is nothing of to draw. */
function asDecks(doc, element, words) {
  const [name, looks] = [element.localName, childOf(element, "spPr")];
  const within = () => [...element.children].map((child) => asDecks(doc, child, words));
  if (name === "wsp") {
    const [content, style] = [childOf(element, "txbx", "txbxContent"), childOf(element, "style")];
    const said = content ? wordsSaid(doc, content, words) : [];
    const box = said.length && made(doc, "p:txBody", {}, boxOf(doc, childOf(element, "bodyPr"), said), made(doc, "a:lstStyle"), ...said);
    const own = made(doc, "p:cNvSpPr", { txBox: childOf(element, "cNvSpPr")?.getAttribute("txBox") });
    return made(doc, "p:sp", {}, nameless(doc, "p:nvSpPr", own), as(doc, "p:spPr", looks), style && as(doc, "p:style", style), box);
  }
  if (name === "wgp" || name === "grpSp") return grouped(doc, as(doc, "p:grpSpPr", childOf(element, "grpSpPr")), within());
  if (name === "pic") return made(doc, "p:pic", {}, nameless(doc, "p:nvPicPr", made(doc, "p:cNvPicPr")), as(doc, "p:blipFill", childOf(element, "blipFill")), as(doc, "p:spPr", looks));
  if (name === "graphicFrame") return framed(doc, childOf(element, "xfrm"), childOf(element, "graphic")?.cloneNode(true));
  if (name !== "AlternateContent") return null;
  const drawn = (childrenOf(element, "Choice").find(known) ?? childOf(element, "Fallback"))?.firstElementChild;
  return drawn ? asDecks(doc, drawn, words) : null;
}

/** What a document's drawing holds (`written`, its XML, with the names it uses), as an element of a slide; null for one with nothing to draw. */
function shapeAsDecks({ written, names, wide, tall }, words) {
  const element = childOf(pieceOf(written, names)?.firstElementChild, "graphic", "graphicData")?.firstElementChild;
  if (!element) return null;
  const doc = element.ownerDocument;
  if (element.localName === "relIds") return framed(doc, null, made(doc, "a:graphic", {}, made(doc, "a:graphicData", { uri: DIAGRAM }, element)));
  if (element.localName !== "wpc") return asDecks(doc, element, words);
  // A canvas is a group as large as itself, on its ground.
  const place = (...more) => made(doc, "a:xfrm", {}, made(doc, "a:off", { x: 0, y: 0 }), made(doc, "a:ext", { cx: wide * EMU, cy: tall * EMU }), ...more);
  const ground = childOf(element, "bg");
  const looks = ground?.children.length && made(doc, "p:spPr", {}, place(), made(doc, "a:prstGeom", { prst: "rect" }), ...ground.children);
  const under = looks && made(doc, "p:sp", {}, nameless(doc, "p:nvSpPr", made(doc, "p:cNvSpPr")), looks);
  const inside = made(doc, "p:grpSpPr", {}, place(made(doc, "a:chOff", { x: 0, y: 0 }), made(doc, "a:chExt", { cx: wide * EMU, cy: tall * EMU })));
  return grouped(doc, inside, [under, ...[...element.children].map((child) => asDecks(doc, child, words))]);
}

/** The relationships an element names, and the pictures among its words. */
const namedIn = (element, { pictures }) => {
  const named = [...element.getElementsByTagName("*")].flatMap((one) => [...one.attributes]).filter(({ namespaceURI }) => namespaceURI === RELATIONS);
  return [...pictures.map(({ id }) => id), ...named.map(({ value }) => value)];
};

/**
 * What draws a document's shapes (`data` is its file, as the light view reads it) in `stage`, a place out of sight, one at
 * a time: given one, as standDrawn tells them, answers it drawn, an element as large as the shape; null where there is
 * nothing to draw. dressed() waits till what is drawn there wears the document's faces; series(n) names a chart's series with no name.
 */
export async function shapeDrawer(data, series, { stage, dressed }) {
  const zip = await globalThis.JSZip.loadAsync(data);
  const book = { files: {} };
  const read = async (path) => {
    const file = path && !book.files[path] && zip.file(path);
    if (file) book.files[path] = { content: await file.async("uint8array") };
  };
  const relsOf = (path) => path.replace(/([^/]+)$/u, "_rels/$1.rels");
  await Promise.all(["word/styles.xml", "word/numbering.xml", ...zip.file(/^word\/theme\//u).map(({ name }) => name)].map(read));
  const settings = await zip.file("word/settings.xml")?.async("string");
  const tab = Number(/<\w+:defaultTabStop\b[^>]*:val="(\d+)"/u.exec(settings ?? "")?.[1] ?? 720);
  const words = { styles: wordStyles(xmlOf(book, "word/styles.xml")), lists: wordLists(xmlOf(book, "word/numbering.xml")), tab };
  const [fromRunFonts, older] = [await linesFromRunFonts(data), laidOutAsOlder(settings)];
  const drawers = new Map(); // by the part the shapes are in
  // The pictures as addresses that stay good as long as the document drawn does.
  const pictures = new Map();
  const inDeck = (path) => path.replace(/^word\//u, "ppt/"); // as light-sheet-pieces.js has the parts
  const readPicture = async (path) => {
    const [kind, bytes, at] = [PICTURES[path.split(".").at(-1).toLowerCase()], partBytes(book, path), inDeck(path)];
    if (!kind || !bytes || pictures.has(at)) return;
    pictures.set(at, await new Promise((done, failed) => {
      const reader = Object.assign(new FileReader(), { onload: () => done(reader.result), onerror: () => failed(reader.error) });
      reader.readAsDataURL(new Blob([bytes], { type: `image/${kind}` }));
    }));
  };
  return async (shape) => {
    const held = nothingHeld();
    const element = shapeAsDecks(shape, { ...words, held });
    if (!element) return null;
    await read(relsOf(shape.path));
    const relations = relationsOf(book, shape.path);
    const named = namedIn(element, held).map((id) => relations.get(id)).filter((one) => one?.path);
    // A diagram's drawing is named by the document, not by the diagram.
    if (named.some(({ kind }) => /^diagram/u.test(kind))) named.push(...[...relations.values()].filter(({ kind }) => kind === "diagramDrawing"));
    await Promise.all(named.flatMap(({ kind, path }) => (kind === "chart" ? [path, relsOf(path)] : [path])).map(read));
    const beside = named.filter(({ kind }) => kind === "chart").flatMap(({ path }) => [...relationsOf(book, path).values()]).filter(({ kind, path }) => path && kind !== "package");
    await Promise.all(beside.map(({ path }) => read(path)));
    await Promise.all([...named, ...beside].filter(({ kind }) => kind === "image").map(({ path }) => readPicture(path)));
    if (!drawers.has(shape.path)) drawers.set(shape.path, pieceDrawer(book, shape.path, (root) => chartAsKept(root, series)));
    const piece = await drawers.get(shape.path)(element, shape.wide, shape.tall, pictures);
    stage.replaceChildren(piece.element);
    await piece.ready;
    // A deck's numbers and marks go in the face of the letters by them, a document's in its Latin one (light-deck-faces.js).
    for (const run of piece.element.querySelectorAll("[data-marks]")) delete run.dataset.marks;
    standHeld(piece.element, held, (id) => pictures.get(inDeck(relations.get(id)?.path ?? "")), older);
    await dressed();
    spaceShapeLines(stage, await linesAhead(stage), fromRunFonts);
    // A chart in it as a picture: its copies, one in each page's header, have no life of their own.
    for (const canvas of piece.element.querySelectorAll("canvas")) {
      const picture = Object.assign(new Image(), { src: canvas.toDataURL(), alt: "" });
      picture.style.cssText = canvas.style.cssText;
      canvas.replaceWith(picture);
    }
    const drawn = piece.element.cloneNode(true);
    piece.dispose();
    return drawn;
  };
}
