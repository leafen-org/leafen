// What stands over a sheet's cells in the light view (light-sheet.js): its pictures, charts, shapes and text boxes, each
// over the cells the file holds it to, moving with them as rows come to be drawn and find their heights. One is drawn as
// the view comes near it. A picture that is no more than one is the browser's own; the rest are drawn as a deck's are
// (light-sheet-pieces.js), which a sheet with none of them loads nothing for.
import { leadsOf } from "./light-sheet-links.js";
import { allOf, attributeOf, childOf, partBytes, relationsOf, xmlOf } from "./light-sheet-parts.js";

const EMU = 9525;
const KINDS = { png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", jpe: "image/jpeg", jfif: "image/jpeg", gif: "image/gif", webp: "image/webp", bmp: "image/bmp", svg: "image/svg+xml" };
const THINGS = ["pic", "sp", "cxnSp", "grpSp", "graphicFrame"];
const CHART = "http://schemas.openxmlformats.org/drawingml/2006/chart";

const number = (element, ...names) => Number(childOf(element, ...names)?.textContent) || 0;
const placeOf = (marker) => marker && { c: number(marker, "col"), x: number(marker, "colOff") / EMU, r: number(marker, "row"), y: number(marker, "rowOff") / EMU };
const pixels = (element, one, other) => element && [Number(element.getAttribute(one)) / EMU || 0, Number(element.getAttribute(other)) / EMU || 0];

/** What of a drawing's choice is drawn: the fallback of one only its maker draws, which a file has for other readers, unless that says no more than that it can't be shown. */
function drawnOf(choice) {
  const [first, fallback] = [childOf(choice, "Choice"), childOf(choice, "Fallback")];
  const wants = first?.getAttribute("Requires") ?? "";
  // Charts of the kinds since 2016, slicers and timelines: their fallback is a box saying so.
  if (/^(?:cx\d*|sle\d*|tsle)$/u.test(wants)) return { unseen: wants.startsWith("cx") ? "charts" : "slicers" };
  return { from: THINGS.some((name) => childOf(fallback, name)) ? fallback : first };
}

/**
 * The things over a sheet, in the order they lie: each its `element` and `kind`, the cells it is held to (`from` and
 * `to`, or `from` and its `size`, or `at` a place of the sheet's), `title`, and `link`, the relationship pressing it
 * follows; and `unseen`, the kinds of those that can't be drawn. `part` is its drawing's, null where it has none.
 */
export function thingsOf(book, tail, sheetPart) {
  const [things, unseen] = [[], new Set()];
  const none = { part: null, things, unseen };
  if (childOf(tail, "controls") || allOf(childOf(tail, "AlternateContent"), "controls").length) unseen.add("controls");
  if (childOf(tail, "oleObjects") || allOf(tail, "oleObject").length) unseen.add("objects");
  const id = attributeOf(childOf(tail, "drawing"), "id");
  const part = id && relationsOf(book, sheetPart).get(id)?.path;
  const root = part ? xmlOf(book, part) : null;
  if (!root) {
    if (id) (unseen.add("pictures"), unseen.add("shapes"));
    return none;
  }
  for (const anchor of root.children) {
    if (!/Anchor$/u.test(anchor.localName)) continue;
    const choice = childOf(anchor, "AlternateContent");
    const { from: holder = anchor, unseen: kind } = choice ? drawnOf(choice) : {};
    if (kind) {
      unseen.add(kind);
      continue;
    }
    const element = [...holder.children].find((child) => THINGS.includes(child.localName));
    if (!element) {
      if (childOf(holder, "contentPart")) unseen.add("objects");
      continue;
    }
    const said = [...element.children].map((child) => childOf(child, "cNvPr")).find(Boolean);
    if (["1", "true"].includes(said?.getAttribute("hidden") ?? "")) continue;
    const chart = element.localName === "graphicFrame" && childOf(element, "graphic", "graphicData")?.getAttribute("uri") === CHART;
    things.push({
      element, kind: chart ? "chart" : element.localName, title: said?.getAttribute("descr") || said?.getAttribute("title") || said?.getAttribute("name") || "",
      link: attributeOf(childOf(said, "hlinkClick"), "id"),
      from: placeOf(childOf(anchor, "from")), to: placeOf(childOf(anchor, "to")),
      size: pixels(childOf(anchor, "ext"), "cx", "cy"), at: pixels(childOf(anchor, "pos"), "x", "y"),
    });
  }
  return { part, things, unseen };
}

/** What a thing is called among those that can't be drawn (light-sheet-more.js). */
export const kindOf = ({ kind }) => (kind === "chart" ? "charts" : kind === "pic" ? "pictures" : "shapes");

/** The last row and column things stand over, by the cells they are held to and, for one held by its size, the sheet's usual cells (`wide` by `tall`). */
export function endOfThings(things, wide, tall) {
  let [r, c] = [-1, -1];
  for (const { from, to, size, at } of things) {
    const end = to ?? { r: (from?.r ?? 0) + Math.ceil(((from?.y ?? at?.[1] ?? 0) + (size?.[1] ?? 0)) / tall), c: (from?.c ?? 0) + Math.ceil(((from?.x ?? at?.[0] ?? 0) + (size?.[0] ?? 0)) / wide) };
    [r, c] = [Math.max(r, end.r), Math.max(c, end.c)];
  }
  return { r, c };
}

/** A thing's turn and whether it is the other way round, as it says. */
function turnOf(element) {
  const frame = childOf(childOf(element, "spPr") ?? childOf(element, "grpSpPr") ?? element, "xfrm");
  const on = (name) => ["1", "true"].includes(frame?.getAttribute(name) ?? "");
  return { turn: (Number(frame?.getAttribute("rot")) || 0) / 60000, across: on("flipH"), over: on("flipV") };
}

/** A picture that is no more than one — whole or cropped, turned or the other way round — as the browser draws it, or null. */
function plainPicture(book, relations, { element, title }) {
  const [fill, looks] = [childOf(element, "blipFill"), childOf(element, "spPr")];
  const blip = childOf(fill, "blip");
  const path = relations.get(attributeOf(blip, "embed"))?.path;
  const type = KINDS[path?.split(".").at(-1).toLowerCase()];
  const line = childOf(looks, "ln");
  const plain = element.localName === "pic" && type && ["rect", undefined].includes(childOf(looks, "prstGeom")?.getAttribute("prst")) && !childOf(looks, "custGeom")
    && (!line || childOf(line, "noFill")) && !childOf(looks, "effectLst")?.children.length && ![...blip.children].some((child) => child.localName !== "extLst") && !childOf(fill, "tile");
  const bytes = plain && partBytes(book, path);
  if (!bytes) return null;
  const cut = Object.fromEntries(["l", "t", "r", "b"].map((side) => [side, (Number(childOf(fill, "srcRect")?.getAttribute(side)) || 0) / 100000]));
  const [wide, tall] = [1 - cut.l - cut.r, 1 - cut.t - cut.b];
  if (wide <= 0 || tall <= 0) return null;
  const address = URL.createObjectURL(new Blob([bytes], { type }));
  const picture = Object.assign(document.createElement("img"), { src: address, alt: title, draggable: false });
  Object.assign(picture.style, { width: `${100 / wide}%`, height: `${100 / tall}%`, left: `${(-100 * cut.l) / wide}%`, top: `${(-100 * cut.t) / tall}%` });
  const { turn, across, over } = turnOf(element);
  const frame = Object.assign(document.createElement("div"), { className: "picture" });
  if (turn || across || over) frame.style.transform = `rotate(${turn}deg) scale(${across ? -1 : 1}, ${over ? -1 : 1})`;
  frame.append(picture);
  const drawn = picture.decode().catch((error) => {
    if (!picture.naturalWidth) throw error;
  });
  return { element: frame, ready: drawn, dispose: () => URL.revokeObjectURL(address) };
}

/**
 * Lays the things of the sheet `shown` over its cells in `grid`: view is the sheet drawn (sheetGrid), whose corner(r, c)
 * says where a cell starts. `chart` is what chartOfCells asks of the page, `ready` waits for what the values of a chart wait for, and
 * failed(kind) is told of one that couldn't be drawn. Answers `drawAll`, which draws every one, as printing wants, and `stop`.
 */
export function layThings({ XLSX, book, shown, grid, view, part, things, chart, ready, failed }) {
  const relations = relationsOf(book, part);
  const over = Object.assign(document.createElement("div"), { className: "over" });
  // One that stands on rows or columns that stay as the sheet is scrolled stays with them (light-sheet-stays.js).
  const staying = new Map();
  const overOf = (from) => {
    const [across, down] = [from && from.c < view.stays.columns, from && from.r < view.stays.rows];
    if (!across && !down) return over;
    const kind = `over${across ? " stays-c" : ""}${down ? " stays-r" : ""}`;
    if (!staying.has(kind)) staying.set(kind, Object.assign(document.createElement("div"), { className: kind }));
    return staying.get(kind);
  };
  let drawer = null;
  let stopped = false;
  const laid = things.map((thing) => {
    const box = Object.assign(document.createElement("div"), { className: "thing", hidden: true });
    box.dataset.kind = thing.kind;
    if (thing.kind !== "pic" && thing.title) box.setAttribute("aria-label", thing.title);
    if (thing.kind !== "pic") box.setAttribute("role", thing.kind === "chart" ? "img" : "group");
    // Where one that links leads, for what tells the page of it (light-linked.js).
    box.leads = thing.link ? leadsOf(XLSX, book, shown, relations.get(thing.link)?.to) : null;
    overOf(thing.from).append(box);
    return { thing, box, size: "", drawing: null, near: false, done: Promise.resolve() };
  });

  // Where a thing stands and how large it is, or null where its first row isn't drawn yet.
  const boundsOf = ({ from, to, size, at, element }) => {
    const start = from ? view.corner(from.r, from.c) : { x: 0, y: 0, wide: Infinity, tall: Infinity };
    const end = to && view.corner(to.r, to.c);
    if (!start || (to && !end)) return null;
    // One held inside a cell that is less wide now than the place it says is at that cell's end.
    let [x, y] = [start.x + Math.min(from?.x ?? 0, start.wide) + (at?.[0] ?? 0), start.y + Math.min(from?.y ?? 0, start.tall) + (at?.[1] ?? 0)];
    let [wide, tall] = end ? [end.x + Math.min(to.x, end.wide) - x, end.y + Math.min(to.y, end.tall) - y] : size ?? [0, 0];
    // One turned on its side is held to cells by what it covers so.
    const turn = Math.abs(turnOf(element).turn) % 180;
    if (end && turn >= 45 && turn < 135) [x, y, wide, tall] = [x + (wide - tall) / 2, y + (tall - wide) / 2, tall, wide];
    return { x, y, wide, tall };
  };
  const draw = (one) => {
    const { thing, box } = one;
    const [wide, tall] = one.size.split("x").map(Number);
    const mine = one.size;
    one.done = (async () => {
      let drawing = plainPicture(book, relations, thing);
      if (!drawing) {
        if (thing.kind === "chart") await ready;
        drawer ??= Promise.all([import("./light-sheet-pieces.js"), import("./light-sheet-chart.js")]).then(([{ pieceDrawer }, { chartOfCells }]) => pieceDrawer(book, part, (root) => chartOfCells(XLSX, book, root, chart)));
        drawing = await (await drawer)(thing.element, wide, tall);
      }
      if (stopped || one.size !== mine) return void drawing.dispose?.();
      one.drawing?.dispose?.();
      one.drawing = drawing;
      box.replaceChildren(drawing.element);
      box.classList.remove("unseen");
      await drawing.ready;
      // A picture of a kind no browser draws (a WMF) comes as words that it is one.
      if (thing.kind === "pic" && !box.querySelector("img, canvas")) throw new Error("the picture can't be drawn");
    })().catch(() => {
      if (stopped) return;
      // Where it stands is seen all the same, by its name.
      box.replaceChildren(Object.assign(document.createElement("span"), { textContent: thing.title, dir: "auto" }));
      box.classList.add("unseen");
      failed(kindOf(thing));
    });
  };
  const seen = new IntersectionObserver((entries) => {
    for (const { target, isIntersecting } of entries) {
      const one = laid.find(({ box }) => box === target);
      one.near ||= isIntersecting;
      if (isIntersecting && !one.drawn) (one.drawn = true, draw(one));
    }
  }, { root: grid, rootMargin: "100%" });
  const place = () => {
    for (const one of laid) {
      const bounds = boundsOf(one.thing);
      one.box.hidden = !bounds || bounds.wide <= 0 || bounds.tall <= 0;
      if (one.box.hidden) continue;
      const { x, y, wide, tall } = bounds;
      Object.assign(one.box.style, { insetInlineStart: `${x}px`, insetBlockStart: `${y}px`, width: `${wide}px`, height: `${tall}px` });
      const size = `${Math.round(wide)}x${Math.round(tall)}`;
      if (size === one.size) continue;
      one.size = size;
      // A picture is as large as its place whatever that is; the rest are drawn for a size.
      if (one.drawn && one.drawing?.element.className !== "picture") draw(one);
    }
  };
  // Rows come to be drawn, and find their heights, as the sheet is scrolled: the table grows with each.
  const table = grid.querySelector("table");
  const grows = new ResizeObserver(place);
  grid.append(over);
  table.before(...staying.values());
  place();
  grows.observe(table);
  for (const { box } of laid) seen.observe(box);
  return {
    async drawAll() {
      place();
      for (const one of laid) if (!one.drawn && !one.box.hidden) (one.drawn = true, draw(one));
      await Promise.all(laid.map(({ done }) => done));
    },
    stop() {
      stopped = true;
      grows.disconnect();
      seen.disconnect();
      for (const { drawing } of laid) drawing?.dispose?.();
      over.remove();
      for (const one of staying.values()) one.remove();
    },
  };
}
