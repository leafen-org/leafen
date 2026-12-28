// The small lines and bars a sheet draws of a row's numbers inside a cell (its sparklines), in the light view
// (light-sheet-more.js).
import { colorOf } from "./light-looks.js";
import { cellsNamed } from "./light-sheet-chart.js";
import { allOf, childOf, childrenOf } from "./light-sheet-parts.js";

const on = (group, name) => ["1", "true"].includes(group.getAttribute(name) ?? "");

/** The sparklines a sheet's part says after its cells, by the address of the cell each is in: its group, and the cells it is of. */
export function sparksOf(tail) {
  const sparks = new Map();
  for (const group of allOf(childOf(tail, "extLst"), "sparklineGroup")) {
    for (const one of childrenOf(childOf(group, "sparklines"), "sparkline")) sparks.set(childOf(one, "sqref")?.textContent.trim().replace(/\$/gu, ""), { group, of: childOf(one, "f")?.textContent });
  }
  return sparks;
}

/** One drawn as large as the cell it is put in, or null for one of no numbers. */
export function sparkDrawn(XLSX, book, sheet, theme, { group, of }) {
  const values = cellsNamed(XLSX, book, of, sheet).map((cell) => (cell?.t === "n" ? cell.v : null));
  const numbers = values.filter((value) => value !== null);
  if (!numbers.length) return null;
  const color = (name, otherwise) => colorOf(childOf(group, name), theme) ?? otherwise;
  const main = color("colorSeries", "#376092");
  const [low, high, type] = [Math.min(...numbers), Math.max(...numbers), group.getAttribute("type") ?? "line"];
  // Which of its points the group has in a color of their own, the first that holds.
  const colorAt = (value, i) => (on(group, "high") && value === high ? color("colorHigh", main) : on(group, "low") && value === low ? color("colorLow", main)
    : on(group, "first") && i === 0 ? color("colorFirst", main) : on(group, "last") && i === values.length - 1 ? color("colorLast", main)
      : on(group, "negative") && value < 0 ? color("colorNegative", main) : null);
  const picture = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  const add = (name, attributes) => {
    const element = picture.appendChild(document.createElementNS(picture.namespaceURI, name));
    for (const [key, value] of Object.entries(attributes)) element.setAttribute(key, String(value));
  };
  picture.setAttribute("viewBox", "0 0 100 100");
  picture.setAttribute("preserveAspectRatio", "none");
  picture.setAttribute("aria-hidden", "true");
  picture.classList.add("spark");
  if (type === "line") {
    const at = (value, i) => [values.length > 1 ? (i * 100) / (values.length - 1) : 50, high === low ? 50 : 100 - ((value - low) * 100) / (high - low)];
    let path = "";
    values.forEach((value, i) => (path += value === null ? "" : `${path && values[i - 1] !== null ? "L" : "M"}${at(value, i).join(" ")}`));
    add("path", { d: path, fill: "none", stroke: main, "stroke-width": (Number(group.getAttribute("lineWeight")) || 0.75) * 4 / 3, "stroke-linejoin": "round", "vector-effect": "non-scaling-stroke" });
    // A point of its own is a line of no length, round at its ends whatever the cell's proportions.
    values.forEach((value, i) => {
      const own = value === null ? null : colorAt(value, i) ?? (on(group, "markers") ? color("colorMarkers", main) : null);
      if (own) add("path", { d: `M${at(value, i).join(" ")}h0`, stroke: own, "stroke-width": 4, "stroke-linecap": "round", "vector-effect": "non-scaling-stroke" });
    });
    return picture;
  }
  const wide = 100 / values.length;
  const [floor, top] = type === "stacked" ? [-1, 1] : [Math.min(0, low), Math.max(0, high)];
  values.forEach((value, i) => {
    if (!value) return;
    const said = type === "stacked" ? Math.sign(value) : value;
    const [from, to] = [said, 0].map((one) => 100 - ((one - floor) * 100) / (top - floor || 1));
    add("rect", { x: i * wide + wide * 0.1, width: wide * 0.8, y: Math.min(from, to), height: Math.max(2, Math.abs(to - from)), fill: colorAt(value, i) ?? main });
  });
  return picture;
}
