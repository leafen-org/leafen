// What a sheet's rules (its conditional formatting) give each cell in the light view (light-sheet.js): the letters, fill
// and lines of the rules that take it, and the color, bar or icon of those that show how large its number is among the
// others. The rules stand in the order the file has them (their priority): what one says, a later one doesn't change,
// and one may be the last for its cells. A formula is worked out apart (light-sheet-formulas.js) and taken once it is;
// one that can't be is left out, and said to be.
import { colorOf, ruleLook, ruleLooks, themeOf } from "./light-looks.js";
import { piecesOf, placeOf } from "./light-formula-refs.js";
import { allOf, childOf, childrenOf } from "./light-sheet-parts.js";

/** Of the cells formulas are asked for, how many a rule has at most; those of a longer range that the sheet uses are asked for alone. */
const ASKED_MOST = 20_000;
const isOn = (value, otherwise = false) => (value == null ? otherwise : ["1", "true"].includes(value));
const wordsOf = (cell) => (cell && cell.t !== "z" ? String(cell.w ?? cell.v ?? "") : "");
const isBlank = (cell) => !cell || cell.t === "z" || (cell.t === "s" && !String(cell.v ?? "").trim());
const rangesOf = (XLSX, sqref) => sqref.trim().split(/\s+/u).filter(Boolean).map((part) => {
  const { s, e } = XLSX.utils.decode_range(part.replace(/\$/gu, ""));
  return { s: { r: Math.max(0, s.r), c: Math.max(0, s.c) }, e: { r: e.r < 0 ? 1048575 : e.r, c: e.c < 0 ? 16383 : e.c } };
});

/** A formula written for the cell its rule starts at, as it is `down` rows and `on` columns from there, its cells those of `sheet` wherever it is asked. */
export function moved(formula, down, on, sheet) {
  const pieces = piecesOf(formula.replace(/^=/u, ""));
  const own = `'${sheet.replace(/'/gu, "''")}'!`;
  const column = (letters) => {
    let c = [...letters.toUpperCase()].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0) + on;
    let said = "";
    for (c = ((c - 1 + 16384) % 16384) + 1; c > 0; c = Math.floor((c - 1) / 26)) said = String.fromCharCode(65 + ((c - 1) % 26)) + said;
    return said;
  };
  const row = (digits) => String(((Number(digits) - 1 + down + 1048576) % 1048576) + 1);
  const shifted = (text) => text.replace(/(\$?)([A-Za-z]{1,3})?(\$?)(\d+)?/gu, (whole, fixed, letters, fixedRow, digits) => {
    if (!whole) return "";
    // Of a row alone ("$3"), the first sign is the row's.
    if (!letters) return digits ? `${fixed}${fixed ? digits : row(digits)}` : whole;
    return `${fixed}${fixed ? letters : column(letters)}${fixedRow}${digits ? (fixedRow ? digits : row(digits)) : ""}`;
  });
  return pieces.map(({ kind, text }, at) => {
    if (!["cell", "rows", "columns"].includes(kind)) return text;
    const second = pieces[at - 1]?.text === ":" && ["cell"].includes(pieces[at - 2]?.kind);
    return `${pieces[at - 1]?.kind === "sheet" || second ? "" : own}${shifted(text)}`;
  }).join("");
}

/** What a formula that is no more than a value or one cell says, of the cell `down` and `on` from its rule's first; undefined where it is more. */
function plainly(book, ws, formula, down, on) {
  const pieces = piecesOf(String(formula ?? "").trim().replace(/^=/u, "")).filter(({ kind }) => kind !== "space");
  const [sign, one] = pieces.length === 2 && /^[-+]$/u.test(pieces[0].text) ? [pieces[0].text === "-" ? -1 : 1, pieces[1]] : [1, pieces.length === 1 ? pieces[0] : null];
  if (one?.kind === "number") return sign * Number(one.text);
  if (one?.kind === "text" && pieces.length === 1) return one.text.slice(1, -1).replace(/""/gu, "\"");
  if (one?.kind === "word" && /^(?:true|false)$/iu.test(one.text)) return one.text.toLowerCase() === "true";
  const at = pieces.length === 2 && pieces[0].kind === "sheet" ? pieces[1] : one;
  if (at?.kind !== "cell") return undefined;
  const [r, c] = placeOf(at) ?? [];
  const [fixedColumn, fixedRow] = [at.text.startsWith("$"), /[A-Za-z]\$/u.test(at.text)];
  const sheet = pieces.length === 2 ? book.Sheets[pieces[0].text.slice(0, -1).replace(/^'|'$/gu, "").replace(/''/gu, "'")] : ws;
  const cell = sheet?.["!data"]?.[fixedRow ? r : r + down]?.[fixedColumn ? c : c + on];
  return cell?.t === "e" || (cell?.t === "z" && cell.f) ? undefined : isBlank(cell) ? null : cell.v;
}

/** One value against another as a sheet compares them: numbers before words, words before true and false, letters of either case alike, nothing as 0 or no words. */
function against(one, other) {
  const kind = (value) => ({ number: 0, string: 1, boolean: 2 })[typeof value];
  const [a, b] = [one ?? (typeof other === "string" ? "" : 0), other ?? (typeof one === "string" ? "" : 0)];
  if (kind(a) !== kind(b)) return kind(a) - kind(b);
  if (typeof a === "string") return a.toLowerCase() === b.toLowerCase() ? 0 : a.toLowerCase() < b.toLowerCase() ? -1 : 1;
  return Number(a) - Number(b);
}

const COMPARES = {
  equal: (value, [one]) => against(value, one) === 0, notEqual: (value, [one]) => against(value, one) !== 0,
  greaterThan: (value, [one]) => against(value, one) > 0, greaterThanOrEqual: (value, [one]) => against(value, one) >= 0,
  lessThan: (value, [one]) => against(value, one) < 0, lessThanOrEqual: (value, [one]) => against(value, one) <= 0,
  between: (value, ends) => against(value, least(ends)) >= 0 && against(value, most(ends)) <= 0,
  notBetween: (value, ends) => against(value, least(ends)) < 0 || against(value, most(ends)) > 0,
};
const least = ([one, other]) => (against(one, other) <= 0 ? one : other);
const most = ([one, other]) => (against(one, other) <= 0 ? other : one);
const HOLDS = { containsText: (words, sought) => words.includes(sought), notContainsText: (words, sought) => !words.includes(sought), beginsWith: (words, sought) => words.startsWith(sought), endsWith: (words, sought) => words.endsWith(sought) };

/** Whether a day (its number in the sheet) is in the time a rule names, seen from today; weeks begin on Sunday. */
function inPeriod(period, value, date1904) {
  const now = new Date();
  const today = Math.round(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate()) / 86400000) + (date1904 ? 24107 : 25569);
  const [day, sunday] = [Math.floor(value), today - now.getDay()];
  const month = (number) => {
    const at = new Date((number - (date1904 ? 24107 : 25569)) * 86400000);
    return at.getUTCFullYear() * 12 + at.getUTCMonth();
  };
  const week = (by) => day >= sunday + by * 7 && day < sunday + (by + 1) * 7;
  return { today: day === today, yesterday: day === today - 1, tomorrow: day === today + 1, last7Days: day > today - 7 && day <= today, thisWeek: week(0), lastWeek: week(-1), nextWeek: week(1),
    thisMonth: month(day) === month(today), lastMonth: month(day) === month(today) - 1, nextMonth: month(day) === month(today) + 1 }[period] ?? false;
}

const channels = (hex) => [1, 3, 5].map((at) => parseInt(hex.slice(at, at + 2), 16));
const between = (one, other, part) => `#${channels(one).map((value, i) => Math.round(value + (channels(other)[i] - value) * part).toString(16).padStart(2, "0")).join("")}`;

/**
 * The rules of a sheet: `tail` is its part after its cells, `ws` the sheet as it is shown. `of(r, c)` is what they give a
 * cell — { css, fill, edges, format, bar, icon, bare } — or null; `asks` are the formulas to work out, each rule's `take`
 * given the cells it takes; `left` is whether a rule was left out. Null for a sheet with none.
 */
export function rulesOf(XLSX, book, tail, ws, sheet) {
  const theme = themeOf(book);
  const date1904 = Boolean(book.Workbook?.WBProps?.date1904);
  const data = ws?.["!data"] ?? [];
  const used = ws?.["!ref"] ? XLSX.utils.decode_range(ws["!ref"]).e : { r: -1, c: -1 };
  const later = allOf(childOf(tail, "extLst"), "conditionalFormatting");
  const blocks = [...childrenOf(tail, "conditionalFormatting"), ...later];
  if (!blocks.length) return null;
  const formats = ruleLooks(book);
  const extended = new Map(later.flatMap((block) => childrenOf(block, "cfRule")).map((rule) => [rule.getAttribute("id"), rule]));
  const named = new Set();
  const rules = blocks.flatMap((block) => {
    const ranges = rangesOf(XLSX, block.getAttribute("sqref") ?? childOf(block, "sqref")?.textContent ?? "");
    return childrenOf(block, "cfRule").map((element) => {
      const id = childOf(element, "extLst") && allOf(childOf(element, "extLst"), "id")[0]?.textContent;
      if (id) named.add(extended.get(id));
      return { element, more: extended.get(id), ranges };
    });
  }).filter(({ element, ranges }) => ranges.length && !named.has(element));
  rules.forEach((rule) => Object.assign(rule, { type: rule.element.getAttribute("type"), priority: Number(rule.element.getAttribute("priority") ?? 1e9), last: isOn(rule.element.getAttribute("stopIfTrue")) }));
  rules.sort((one, other) => one.priority - other.priority);

  const takes = (rule, r, c) => rule.ranges.some(({ s, e }) => r >= s.r && r <= e.r && c >= s.c && c <= e.c);
  const cellsOf = function* cellsOf({ ranges }) {
    for (const { s, e } of ranges) for (let r = s.r; r <= Math.min(e.r, used.r); r += 1) for (let c = s.c; c <= Math.min(e.c, used.c); c += 1) if (data[r]?.[c]) yield data[r][c];
  };
  const numbersOf = (rule) => (rule.numbers ??= Float64Array.from([...cellsOf(rule)].filter(({ t }) => t === "n").map(({ v }) => v)).sort());
  // A place along the numbers a scale, a bar or icons say; undefined where its formula is more than a value or a cell.
  const markOf = (rule, stop) => {
    const [numbers, type] = [numbersOf(rule), stop.getAttribute("type")];
    const said = stop.getAttribute("val") ?? childOf(stop, "f")?.textContent;
    const [low, high] = [numbers[0], numbers.at(-1)];
    if (type === "min") return low;
    if (type === "max") return high;
    if (type === "autoMin") return Math.min(0, low);
    if (type === "autoMax") return Math.max(0, high);
    const value = plainly(book, ws, said, 0, 0);
    if (typeof value !== "number") return undefined;
    if (type === "percent") return low + ((high - low) * value) / 100;
    if (type !== "percentile") return value;
    const at = ((numbers.length - 1) * Math.min(100, Math.max(0, value))) / 100;
    return numbers[Math.floor(at)] + (numbers[Math.ceil(at)] - numbers[Math.floor(at)]) * (at % 1);
  };
  const marksOf = (rule, stops) => (rule.marks ??= stops.map((stop) => markOf(rule, stop)));

  const scale = (rule, value) => {
    const element = childOf(rule.element, "colorScale");
    const [marks, colors] = [marksOf(rule, childrenOf(element, "cfvo")), childrenOf(element, "color").map((color) => colorOf(color, theme) ?? "#ffffff")];
    if (marks.some((mark) => mark === undefined)) return null;
    const next = marks.findIndex((mark) => value <= mark);
    if (next <= 0) return colors[next === 0 ? 0 : colors.length - 1];
    return between(colors[next - 1], colors[next], (value - marks[next - 1]) / (marks[next] - marks[next - 1] || 1));
  };
  const bar = (rule, value) => {
    const [plain, more] = [childOf(rule.element, "dataBar"), childOf(rule.more, "dataBar")];
    const element = more ?? plain;
    const [low, high] = marksOf(rule, childrenOf(element, "cfvo"));
    if (low === undefined || high === undefined) return null;
    const color = (name) => colorOf(childOf(element, name), theme);
    const base = color("fillColor") ?? colorOf(childOf(plain, "color"), theme) ?? color("color") ?? "#638ec6";
    const [shortest, longest] = [[more, "minLength", 0], [more, "maxLength", 100]].map(([from, name, otherwise]) => Number((from ?? plain).getAttribute(name) ?? (from ? otherwise : name === "minLength" ? 10 : 90)) / 100);
    const part = (number) => Math.min(1, Math.max(0, (number - low) / (high - low || 1)));
    const axis = more && low < 0 && element.getAttribute("axisPosition") !== "none" ? (high <= 0 ? 1 : element.getAttribute("axisPosition") === "middle" ? 0.5 : -low / (high - low)) : 0;
    const looks = { gradient: isOn(more?.getAttribute("gradient"), true), edge: more ? (isOn(more.getAttribute("border")) ? color("borderColor") : null) : base, axis: axis ? color("axisColor") ?? "#000000" : null, at: axis };
    if (!axis) return { ...looks, from: 0, to: shortest + (longest - shortest) * part(value), color: base };
    const negative = value < 0;
    const length = negative ? axis * Math.min(1, value / low) : (1 - axis) * Math.min(1, value / (high || 1));
    const edge = negative && looks.edge && !isOn(element.getAttribute("negativeBarBorderColorSameAsPositive"), true) ? color("negativeBorderColor") ?? looks.edge : looks.edge;
    return { ...looks, edge, from: negative ? axis - length : axis, to: negative ? axis : axis + length, back: negative, color: negative && !isOn(element.getAttribute("negativeBarColorSameAsPositive")) ? color("negativeFillColor") ?? "#ff0000" : base };
  };
  const icon = (rule, value) => {
    const element = childOf(rule.element, "iconSet");
    const stops = childrenOf(element, "cfvo");
    const marks = marksOf(rule, stops);
    if (marks.some((mark, at) => at && mark === undefined)) return null;
    let at = stops.length - 1;
    while (at > 0 && !(isOn(stops[at].getAttribute("gte"), true) ? value >= marks[at] : value > marks[at])) at -= 1;
    const own = childrenOf(element, "cfIcon")[at];
    if (own) return own.getAttribute("iconSet") === "NoIcons" ? null : { set: own.getAttribute("iconSet"), at: Number(own.getAttribute("iconId")) };
    return { set: element.getAttribute("iconSet") ?? "3TrafficLights1", at: isOn(element.getAttribute("reverse")) ? stops.length - 1 - at : at };
  };

  const counts = (rule) => (rule.counts ??= [...cellsOf(rule)].reduce((all, cell) => {
    if (!isBlank(cell)) all.set(String(cell.v).toLowerCase(), (all.get(String(cell.v).toLowerCase()) ?? 0) + 1);
    return all;
  }, new Map()));
  const formulasOf = ({ element }) => (childrenOf(element, "formula").length ? childrenOf(element, "formula") : childrenOf(element, "f")).map((formula) => formula.textContent);
  const attribute = (rule, name) => rule.element.getAttribute(name);
  // Whether a rule takes a cell; undefined where its formula has to be worked out for that.
  const holds = (rule, r, c, cell) => {
    const [down, on] = [r - rule.ranges[0].s.r, c - rule.ranges[0].s.c];
    const [value, number] = [isBlank(cell) ? null : cell.v, cell?.t === "n" ? cell.v : null];
    if (rule.taken) return rule.taken.has(rule.byRow ? `${r},${rule.ranges.find(({ s, e }) => r >= s.r && r <= e.r && c >= s.c && c <= e.c).s.c}` : `${r},${c}`);
    switch (rule.type) {
      case "cellIs": {
        if (cell?.t === "e") return false;
        const ends = formulasOf(rule).map((formula) => plainly(book, ws, formula, down, on));
        return ends.includes(undefined) ? undefined : COMPARES[attribute(rule, "operator") ?? "equal"]?.(value, ends);
      }
      case "containsText": case "notContainsText": case "beginsWith": case "endsWith": {
        const sought = attribute(rule, "text") ?? plainly(book, ws, formulasOf(rule).at(-1), down, on);
        return sought == null ? undefined : HOLDS[rule.type](wordsOf(cell).toLowerCase(), String(sought).toLowerCase());
      }
      case "containsBlanks": return isBlank(cell);
      case "notContainsBlanks": return !isBlank(cell);
      case "containsErrors": return cell?.t === "e";
      case "notContainsErrors": return cell?.t !== "e";
      case "duplicateValues": return !isBlank(cell) && counts(rule).get(String(cell.v).toLowerCase()) > 1;
      case "uniqueValues": return !isBlank(cell) && counts(rule).get(String(cell.v).toLowerCase()) === 1;
      case "timePeriod": return number !== null && inPeriod(attribute(rule, "timePeriod"), number, date1904);
      case "top10": {
        const [numbers, rank] = [numbersOf(rule), Number(attribute(rule, "rank") ?? 10)];
        const many = Math.min(numbers.length, isOn(attribute(rule, "percent")) ? Math.max(1, Math.floor((numbers.length * rank) / 100)) : rank);
        return number !== null && many > 0 && (isOn(attribute(rule, "bottom")) ? number <= numbers[many - 1] : number >= numbers[numbers.length - many]);
      }
      case "aboveAverage": {
        const numbers = numbersOf(rule);
        const mean = (rule.mean ??= numbers.reduce((sum, one) => sum + one, 0) / numbers.length);
        const wide = Number(attribute(rule, "stdDev") ?? 0) && (rule.wide ??= Math.sqrt(numbers.reduce((sum, one) => sum + (one - mean) ** 2, 0) / Math.max(1, numbers.length - 1))) * Number(attribute(rule, "stdDev"));
        const above = isOn(attribute(rule, "aboveAverage"), true);
        const from = above ? mean + wide : mean - wide;
        return number !== null && ((above ? number > from : number < from) || (isOn(attribute(rule, "equalAverage")) && number === from));
      }
      default: return undefined;
    }
  };
  const lookOf = (rule) => (rule.look ??= childOf(rule.element, "dxf") ? ruleLook(childOf(rule.element, "dxf"), theme) : formats[Number(attribute(rule, "dxfId") ?? NaN)] ?? { css: {}, fill: null, edges: {}, format: null });

  const known = new Map();
  const given = (r, c) => {
    const cell = data[r]?.[c];
    const number = cell?.t === "n" ? cell.v : null;
    let look = null;
    for (const rule of rules) {
      if (!takes(rule, r, c)) continue;
      const shows = { colorScale: scale, dataBar: bar, iconSet: icon }[rule.type];
      if (shows) {
        const said = number === null ? null : shows(rule, number);
        if (!said) continue;
        look ??= { css: {}, fill: null, edges: {}, format: null };
        if (rule.type === "colorScale") look.fill ??= said;
        else if (rule.type === "dataBar") look.bar ??= said;
        else look.icon ??= said;
        if (!isOn((childOf(rule.more, rule.type) ?? childOf(rule.element, rule.type)).getAttribute("showValue"), true)) look.bare = true;
        continue;
      }
      if (!holds(rule, r, c, cell)) continue;
      const { css, fill, edges, format } = lookOf(rule);
      look = { ...look, css: { ...css, ...look?.css }, fill: look?.fill ?? fill, edges: { ...edges, ...look?.edges }, format: look?.format ?? format };
      if (rule.last) break;
    }
    return look;
  };

  // The rules whose formulas are to be worked out: of a cell's value against one, or its own.
  const asks = [];
  let left = false;
  for (const rule of rules) {
    if (["colorScale", "dataBar", "iconSet"].includes(rule.type)) {
      const stops = childrenOf(childOf(rule.more, rule.type) ?? childOf(rule.element, rule.type), "cfvo");
      left ||= numbersOf(rule).length > 0 && marksOf(rule, stops).some((mark, at) => mark === undefined && !(rule.type === "iconSet" && !at));
      continue;
    }
    const [{ s }] = rule.ranges;
    const written = formulasOf(rule);
    if (rule.type !== "expression" && holds(rule, s.r, s.c, data[s.r]?.[s.c]) !== undefined) continue;
    const compares = { equal: "=", notEqual: "<>", greaterThan: ">", greaterThanOrEqual: ">=", lessThan: "<", lessThanOrEqual: "<=" }[attribute(rule, "operator") ?? "equal"];
    const own = `${XLSX.utils.encode_cell(s)}`;
    const formula = rule.type === "expression" ? written[0] : rule.type === "cellIs" && compares ? `${own}${compares}(${written[0]})`
      : rule.type === "cellIs" && written.length > 1 ? `${attribute(rule, "operator") === "notBetween" ? "NOT" : ""}(AND(${own}>=MIN(${written}),${own}<=MAX(${written})))` : written[0];
    if (!formula) {
      left = true;
      continue;
    }
    const cells = [];
    // A formula that says the same all along a row, as one that colors a row by one of its cells, is asked once for it.
    rule.byRow = moved(formula, 0, 1, sheet) === moved(formula, 0, 0, sheet) && !/\b(?:COLUMN|CELL|RAND|RANDBETWEEN)\s*\(/iu.test(formula);
    const lastOf = (range) => (rule.byRow ? range.s.c : range.e.c);
    const whole = rule.ranges.reduce((sum, range) => sum + (range.e.r - range.s.r + 1) * (lastOf(range) - range.s.c + 1), 0) <= ASKED_MOST;
    for (const range of rule.ranges) for (let r = range.s.r; r <= (whole ? range.e.r : Math.min(range.e.r, used.r)); r += 1) for (let c = range.s.c; c <= (whole ? lastOf(range) : Math.min(lastOf(range), used.c)); c += 1) cells.push([r, c, moved(formula, r - s.r, c - s.c, sheet)]);
    rule.taken = new Set();
    asks.push({ cells, take: (taken) => (rule.taken = taken) });
  }
  return {
    asks,
    get left() {
      return left;
    },
    // Whether any may take a cell of a row.
    inRow: (r) => rules.some(({ ranges }) => ranges.some(({ s, e }) => r >= s.r && r <= e.r)),
    again: () => {
      known.clear();
      for (const rule of rules) for (const kept of ["numbers", "marks", "counts", "mean", "wide"]) delete rule[kept];
    },
    of(r, c) {
      const key = r * 16384 + c;
      if (!known.has(key)) {
        let look = null;
        try {
          look = r < 0 || c < 0 ? null : given(r, c);
        } catch {
          left = true; // a rule that says what no rule does
        }
        known.set(key, look);
      }
      return known.get(key);
    },
  };
}
