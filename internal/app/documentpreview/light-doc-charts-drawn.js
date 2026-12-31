// What a Word document has drawn in it, drawn out of sight for the light view (light-doc-charts.js). Its shapes are drawn
// by light-doc-shapes.js. Its charts are drawn here, each as a picture of it: as what draws a sheet's draws it
// (light-sheet-pieces.js), its words and its frame, which stand beside the drawing there, in the picture too. One of a
// kind that isn't drawn is its title and its values in a table.
import { relsOf } from "./light-doc-charts.js";
import { keepHangulFace } from "./light-hangul.js";
import { chartAsKept } from "./light-sheet-chart.js";
import { allOf, childOf, childrenOf, relationsOf, xmlOf } from "./light-sheet-parts.js";
import { pieceDrawer } from "./light-sheet-pieces.js";

const SCHEMAS = "http://schemas.openxmlformats.org/";
const RELATIONS = `${SCHEMAS}officeDocument/2006/relationships`;
/** How many of the picture's points a pixel of the page is: a page is read enlarged, on a screen of finer points, and printed. */
const FINE = 3;
/** The most points a picture has, in all and along a side: of more, a browser makes an empty one, Safari's the first. */
const [MOST, LONGEST] = [16_000_000, 16_000];

/** A part made here that has every chart of the document, by the chart's own path: they are in its text, its headers and its notes, each with names of its own. */
const ALL = "word/leafen-charts.xml";

/** The parts a document's charts are drawn from, as those of a workbook are read (light-sheet-parts.js). */
async function partsOf(data, charts) {
  const zip = await globalThis.JSZip.loadAsync(data);
  const files = {};
  const read = async (path) => {
    const file = !files[path] && zip.file(path);
    if (file) files[path] = { content: await file.async("uint8array") };
  };
  const parts = [...new Set(charts.map(({ part }) => part))];
  await Promise.all([...zip.file(/^word\/theme\//u).map(({ name }) => name), ...parts, ...parts.map(relsOf)].map(read));
  // What a chart's looks are kept in, and the pictures it is filled with; not the workbook of its values.
  await Promise.all(parts.flatMap((part) => [...relationsOf({ files }, part).values()]).filter(({ kind, path }) => path && kind !== "package").map(({ path }) => read(path)));
  const named = parts.map((part) => `<Relationship Id="${part}" Type="${RELATIONS}/chart" Target="/${part}"/>`).join("");
  files[relsOf(ALL)] = { content: new TextEncoder().encode(`<Relationships>${named}</Relationships>`) };
  return { files };
}

/** A chart as a slide has one, for what draws them. */
function framed(id) {
  const names = `xmlns:p="${SCHEMAS}presentationml/2006/main" xmlns:a="${SCHEMAS}drawingml/2006/main" xmlns:c="${SCHEMAS}drawingml/2006/chart" xmlns:r="${RELATIONS}"`;
  const chart = `<a:graphic><a:graphicData uri="${SCHEMAS}drawingml/2006/chart"><c:chart r:id="${id}"/></a:graphicData></a:graphic>`;
  return new DOMParser().parseFromString(`<p:graphicFrame ${names}><p:nvGraphicFramePr><p:cNvPr id="2" name=""/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm/>${chart}</p:graphicFrame>`, "application/xml").documentElement;
}

/** What a chart's title says, or "". */
const titleOf = (root) => {
  const title = childOf(root, "chart", "title");
  return allOf(title, "t").concat(allOf(title, "v")).map((one) => one.textContent).join("");
};
/** The values a reference keeps, in their places. */
function keptIn(source) {
  const kept = childrenOf(source?.firstElementChild, "strCache")[0] ?? childrenOf(source?.firstElementChild, "numCache")[0] ?? childOf(source?.firstElementChild, "multiLvlStrCache", "lvl") ?? source?.firstElementChild;
  const values = [];
  for (const point of childrenOf(kept, "pt")) values[Number(point.getAttribute("idx"))] = childOf(point, "v")?.textContent ?? "";
  return values;
}

/** A chart of a kind that isn't drawn: its title, and its values in a table, as much of it as its place has room for. */
function tableOf(root, series, wide, tall) {
  const table = Object.assign(document.createElement("div"), { dir: "auto" });
  table.style.cssText = `box-sizing: border-box; width: ${wide}px; height: ${tall}px; overflow: hidden; padding: 8px; border: 1px solid #d9d9d9; background: #fff; color: #404040; font: 12px/18px var(--light-doc-font, sans-serif)`;
  const line = (cells, bold) => {
    const row = table.appendChild(document.createElement("div"));
    row.style.cssText = `display: flex; border-block-end: 1px solid #e3e3e3; font-weight: ${bold ? 600 : 400}`;
    cells.forEach((words, at) => {
      const cell = row.appendChild(document.createElement("span"));
      cell.style.cssText = `flex: 1 1 0; min-width: 0; padding-inline: 4px; overflow: hidden; white-space: nowrap; text-align: ${at ? "end" : "start"}`;
      cell.textContent = words;
    });
  };
  const title = titleOf(root);
  if (title) {
    const said = table.appendChild(Object.assign(document.createElement("div"), { textContent: title }));
    said.style.cssText = "margin-block-end: 6px; font-size: 14px; font-weight: 600; line-height: 20px; text-align: center; white-space: nowrap; overflow: hidden";
  }
  const all = allOf(root, "ser");
  const along = keptIn(childOf(all[0], "cat") ?? childOf(all[0], "xVal"));
  const values = all.map((one) => keptIn(childOf(one, "val") ?? childOf(one, "yVal")));
  line(["", ...all.map((one, at) => keptIn(childOf(one, "tx"))[0] ?? series(at + 1))], true);
  const room = Math.floor((tall - 18 - (title ? 26 : 0)) / 19) - 1;
  const count = Math.max(along.length, ...values.map(({ length }) => length));
  for (let at = 0; at < Math.min(count, room); at += 1) line(at === room - 1 && count > room ? ["…"] : [along[at] ?? String(at + 1), ...values.map((one) => one[at] ?? "")]);
  return table;
}

/** The words of a text as they stand, a line at a time: each line's words, and where they are. */
function linesIn(text) {
  const range = document.createRange();
  const lines = [];
  for (let at = 0; at < text.length; at += 1) {
    range.setStart(text, at);
    range.setEnd(text, at + 1);
    const box = range.getClientRects()[0];
    if (!box) continue;
    const last = lines.at(-1);
    if (last && Math.abs(last.top - box.top) < 2) last.words += text.data[at];
    else lines.push({ words: text.data[at], left: box.left, top: box.top });
  }
  return lines;
}

/** Draws what stands in `element` — its grounds, its lines, its words, the charts and marks in it — on `pen`, whose corner is at `from`, `fine` points to a pixel. */
async function paint(pen, element, from, charts, fine) {
  const [style, box] = [getComputedStyle(element), element.getBoundingClientRect()];
  const [x, y] = [box.left - from.left, box.top - from.top];
  if (element instanceof SVGElement) {
    const mark = new Image();
    mark.src = `data:image/svg+xml,${encodeURIComponent(new XMLSerializer().serializeToString(element))}`;
    await mark.decode();
    return pen.drawImage(mark, x, y, box.width, box.height);
  }
  pen.fillStyle = style.backgroundColor;
  pen.fillRect(x, y, box.width, box.height);
  const chart = charts.get(element);
  if (chart) return pen.drawImage(chart.renderToCanvas({ pixelRatio: fine }), x, y, box.width, box.height);
  pen.save();
  if (style.overflow !== "visible") {
    pen.beginPath();
    pen.rect(x, y, box.width, box.height);
    pen.clip();
  }
  const [top, right, bottom, left] = ["Top", "Right", "Bottom", "Left"].map((side) => [parseFloat(style[`border${side}Width`]) || 0, style[`border${side}Color`]]);
  for (const [color, ...edge] of [[top[1], x, y, box.width, top[0]], [bottom[1], x, y + box.height - bottom[0], box.width, bottom[0]], [left[1], x, y, left[0], box.height], [right[1], x + box.width - right[0], y, right[0], box.height]]) {
    pen.fillStyle = color;
    pen.fillRect(...edge);
  }
  for (const child of element.childNodes) {
    if (child.nodeType === Node.ELEMENT_NODE) await paint(pen, child, from, charts, fine);
    if (child.nodeType !== Node.TEXT_NODE) continue;
    pen.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    pen.fillStyle = style.color;
    pen.direction = style.direction;
    pen.textAlign = "left";
    for (const { words, left: start, top: above } of linesIn(child)) pen.fillText(words, start - from.left, above - from.top + pen.measureText(words).fontBoundingBoxAscent);
  }
  pen.restore();
}

/** Where they are drawn: laid out, and out of sight, in the faces dress(stage) gives it; `dressed` as that answers. */
function placeOut(dress = keepHangulFace) {
  const stage = document.createElement("div");
  stage.inert = true;
  stage.dir = "ltr";
  stage.style.cssText = "position: fixed; inset-block-start: 0; left: -100000px; visibility: hidden; contain: layout style; width: max-content; height: max-content; overflow: visible";
  document.body.append(stage);
  return { stage, dressed: dress(stage) };
}

/** What draws a document's charts, each a picture's address and what its title says, or null where there is no such chart. */
async function chartDrawer(data, charts, series, stage) {
  const book = await partsOf(data, charts);
  const pieceOf = pieceDrawer(book, ALL, (root) => chartAsKept(root, series));
  return async ({ part, wide, tall }) => {
    const root = xmlOf(book, part);
    if (!root) return null;
    const fine = Math.min(FINE, Math.sqrt(MOST / (wide * tall)), LONGEST / Math.max(wide, tall));
    const canvas = Object.assign(document.createElement("canvas"), { width: Math.max(1, Math.round(wide * fine)), height: Math.max(1, Math.round(tall * fine)) });
    const pen = canvas.getContext("2d");
    pen.scale(canvas.width / wide, canvas.height / tall);
    let piece = null;
    try {
      piece = await pieceOf(framed(part), wide, tall);
      stage.replaceChildren(piece.element);
      await piece.ready;
    } catch {
      piece?.dispose();
      piece = null;
      stage.replaceChildren(tableOf(root, series, wide, tall));
    }
    const inIt = new Map([...(piece?.charts ?? [])].map((chart) => [chart.getDom(), chart]));
    await paint(pen, stage.firstElementChild, stage.getBoundingClientRect(), inIt, fine);
    piece?.dispose();
    return { src: canvas.toDataURL(), title: titleOf(root) };
  };
}

/**
 * Draws what a document has drawn in it (`drawings`, as standDrawn tells them, in the file `data`), one after another:
 * `draw(drawing)` answers a chart's picture ({ src, title }) or a shape ({ element }), or null. series(n) names a
 * series with no name; dress(stage) has the shapes drawn there in the document's faces. `stop` lets go of the places they
 * are drawn in.
 */
export async function drawingsDrawn(data, drawings, series, dress) {
  const charts = drawings.filter(({ part }) => part);
  const [chartPlace, shapePlace] = [charts.length > 0 && placeOut(), charts.length < drawings.length && placeOut(dress)];
  const chart = chartPlace && await chartDrawer(data, charts, series, chartPlace.stage);
  const shape = shapePlace && await import("./light-doc-shapes.js").then(({ shapeDrawer }) => shapeDrawer(data, series, shapePlace));
  const draw = async (drawing) => {
    if (drawing.part) return chart(drawing);
    const element = await shape(drawing);
    return element && { element };
  };
  return { draw, stop: () => [chartPlace, shapePlace].forEach((place) => place && place.stage.remove()) };
}
