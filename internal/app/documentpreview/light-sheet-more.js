// What a sheet of an Excel file shows beside its cells' words, in the light view (light-sheet.js): what its rules give
// them (light-sheet-rules.js), the marks of a note, a list to pick from and a small chart in a cell, and what stands over
// the cells (light-sheet-drawing.js). SheetJS keeps none of it. The sheet is drawn first: what takes time — a formula of
// its rules, a chart — comes after it. What can't be drawn is said in a line over the sheet, by the kinds of it.
import { themeOf } from "./light-looks.js";
import { numberWords } from "./light-number-words.js";
import { endOfThings, kindOf, layThings, thingsOf } from "./light-sheet-drawing.js";
import { iconOf } from "./light-sheet-icons.js";
import { noteCard, notesOf } from "./light-sheet-notes.js";
import { afterCells, allOf, childOf, childrenOf } from "./light-sheet-parts.js";
import { rulesOf } from "./light-sheet-rules.js";
import { sparkDrawn, sparksOf } from "./light-sheet-sparks.js";

/** The kinds of what can't be drawn, by what each is called in the page's words. */
const KINDS = { charts: "unseenCharts", pictures: "unseenPictures", shapes: "unseenShapes", slicers: "unseenSlicers", controls: "unseenControls", objects: "unseenObjects", rules: "unseenRules" };

/** The ranges of cells that take one of a list, which their maker has an arrow shown at. */
function listsOf(XLSX, tail) {
  const lists = [...childrenOf(childOf(tail, "dataValidations"), "dataValidation"), ...allOf(childOf(tail, "extLst"), "dataValidation")];
  return lists.filter((one) => one.getAttribute("type") === "list" && !["1", "true"].includes(one.getAttribute("showDropDown") ?? ""))
    .flatMap((one) => (one.getAttribute("sqref") ?? childOf(one, "sqref")?.textContent ?? "").trim().split(/\s+/u).filter(Boolean)).map((ref) => XLSX.utils.decode_range(ref.replace(/\$/gu, "")));
}

/** A bar as a cell's ground: how much of its number it is, from the cell's start on, or from where 0 is. */
function barDrawn({ from, to, color, gradient, edge, axis, at, back }, fromRight) {
  const stop = (part) => `calc(2px + (100% - 4px) * ${part})`;
  const way = fromRight ? "to left" : "to right";
  const light = gradient ? `color-mix(in srgb, ${color} 20%, #fff)` : color;
  const fill = `linear-gradient(${way}, transparent ${stop(from)}, ${back ? light : color} ${stop(from)}, ${back ? color : light} ${stop(to)}, transparent ${stop(to)})`;
  const edges = edge && to > from ? [`linear-gradient(${way}, transparent ${stop(from)}, ${edge} ${stop(from)} calc(${stop(from)} + 1px), transparent calc(${stop(from)} + 1px) calc(${stop(to)} - 1px), ${edge} calc(${stop(to)} - 1px) ${stop(to)}, transparent ${stop(to)})`] : [];
  const zero = axis ? [`linear-gradient(${way}, transparent ${stop(at)}, ${axis} ${stop(at)} calc(${stop(at)} + 1px), transparent calc(${stop(at)} + 1px))`] : [];
  return [...edges, ...zero, fill].map((ground) => `${ground} center / 100% calc(100% - 4px) no-repeat`).join(", ");
}

/** What `work` answers, or `otherwise` where the file says it in no way it can be read: its cells are shown all the same. */
function safely(work, otherwise) {
  try {
    return work();
  } catch {
    return otherwise;
  }
}

const mark = (className) => Object.assign(document.createElement("i"), { className, ariaHidden: "true" });

/**
 * What a book's sheets show beside their words. `grid` is where the sheet is drawn and `note` the line over it, `marks`
 * has a sheet's cells know their formats, and `worked` waits for the formulas the file kept no value of.
 */
export function sheetsMore({ XLSX, book, parts, region, say, grid, note, marks, marked, worked }) {
  const theme = themeOf(book);
  const date1904 = Boolean(book.Workbook?.WBProps?.date1904);
  const kept = new Map();
  const readOf = (name) => {
    if (!kept.has(name)) {
      const part = parts.get(name) ?? "";
      const tail = safely(() => afterCells(book, part), null);
      kept.set(name, tail && { tail, ...safely(() => thingsOf(book, tail, part), { part: null, things: [], unseen: new Set(["shapes"]) }),
        notes: safely(() => notesOf(book, part), new Map()), lists: safely(() => listsOf(XLSX, tail), []), sparks: safely(() => sparksOf(tail), new Map()) });
    }
    return kept.get(name);
  };
  const tell = (unseen) => {
    const kinds = Object.keys(KINDS).filter((kind) => unseen.has(kind)).map((kind) => say[KINDS[kind]]);
    note.hidden = !kinds.length;
    note.textContent = kinds.length ? `${say.unseenHere} ${kinds.join(", ")}` : "";
  };
  /** One sheet's, as `ws` has its cells (sorted, it may be): what sheetGrid asks of it, and `over(view)`, once it is drawn. */
  return (name, ws, { folded, wide, tall }) => {
    const said = readOf(name);
    if (!said) return (tell(new Set()), { over() {}, chosen() {}, stop() {} });
    const { tail, part, things, notes, lists, sparks } = said;
    const unseen = new Set(said.unseen);
    const rules = safely(() => rulesOf(XLSX, book, tail, ws, name), undefined);
    if (rules === undefined) unseen.add("rules");
    // Rows folded away have no place for what stands over them.
    if (folded) for (const thing of things) unseen.add(kindOf(thing));
    const fromRight = grid.dir === "rtl";
    let stopped = false;
    let laid = null;
    let card = null;
    // A cell's place in the file, whose rows a sheet sorted on this screen has in another order.
    const inFile = (r) => ws?.["!order"]?.[r] ?? r;
    const address = (r, c) => XLSX.utils.encode_cell({ r: inFile(r), c });
    tell(unseen);
    return {
      // Its rows and columns end no sooner than what it shows without words does.
      end: folded ? null : [...sparks.keys(), ...notes.keys()].map((ref) => XLSX.utils.decode_cell(ref)).reduce((end, { r, c }) => ({ r: Math.max(end.r, r), c: Math.max(end.c, c) }), endOfThings(things, wide, tall)),
      ruled: rules && ((r, c, look) => {
        const given = rules.of(r, c);
        return given ? { ...look, font: { ...look?.font, css: { ...look?.font.css, ...given.css } }, fill: given.fill ?? look?.fill ?? null, edges: { ...look?.edges, ...given.edges } } : look;
      }),
      dress(td, r, c, value) {
        const [given, words] = [rules?.of(r, c), td.firstElementChild];
        if (given?.bar) td.style.background = `${barDrawn(given.bar, fromRight)}, ${given.fill ?? (td.style.backgroundColor || "#fff")}`;
        if (given?.format && value?.t === "n") (words.firstElementChild ?? words).textContent = numberWords(XLSX, given.format, value.v, date1904, region);
        if (given?.bare && words) words.style.visibility = "hidden";
        const icon = given?.icon && iconOf(given.icon);
        if (icon) td.append(icon);
        const spark = sparks.get(address(r, c));
        const drawn = spark && safely(() => sparkDrawn(XLSX, book, name, theme, spark), null);
        if (drawn) td.append(drawn);
        if (lists.some(({ s, e }) => inFile(r) >= s.r && inFile(r) <= e.r && c >= s.c && c <= e.c)) td.append(mark("list-mark"));
        const comment = notes.get(address(r, c));
        if (comment) (td.append(mark("note-mark")), td.setAttribute("aria-description", comment.map(({ words: text }) => text).join("\n")));
      },
      over(view) {
        if (notes.size) card = noteCard(grid, (r, c) => notes.get(address(r, c)), view.corner);
        if (things.length && !folded) {
          laid = layThings({ XLSX, book, shown: name, grid, view, part, things, ready: worked,
            chart: { marked: marks, region, series: (at) => `${say.chartSeries} ${at}` },
            failed: (kind) => (unseen.add(kind), tell(unseen)) });
        }
        if (rules?.left) (unseen.add("rules"), tell(unseen));
        if (!rules) return;
        // The formulas of its rules wait for those of its cells, and the rules are read again once either are known.
        void worked.then(async (given) => {
          if (stopped) return;
          if (given.size) rules.again();
          if (rules.asks.length) {
            const taken = await (await import("./light-sheet-formulas.js")).truthsOf(XLSX, book, name, ws, parts, marked, region, rules.asks);
            if (stopped) return;
            rules.asks.forEach(({ take }, at) => take(taken[at] ?? new Set()));
            if (taken.includes(null)) (unseen.add("rules"), tell(unseen));
            rules.again();
          }
          if (given.size || rules.asks.length) view.redraw(rules.inRow);
        }).catch(() => undefined);
      },
      chosen: (place) => card?.chosen(place),
      drawAll: () => laid?.drawAll(),
      stop() {
        stopped = true;
        laid?.stop();
        card?.stop();
      },
    };
  };
}
