// A sheet's conditional formats as the rules side sheet has them (RulesPanel.tsx): what the engine tells of a rule
// (home.manageRules) made into what the sheet's boxes hold, and those made into what the engine takes. A rule of a kind
// the boxes don't make, from another program's file — the ten highest, those above the average, an icon set — keeps
// all it says: its cells and its look change here, or its place alone.
import { t, type MessageKey } from "../i18n";

/** A colour as the engine tells it: 0xRRGGBB, or one of the theme's, lighter or darker by thousandths. */
export type Told = "Auto" | { Rgb: number } | { Theme: [number, number] };
type Point = "Min" | "Max" | { Number: number } | { Percent: number } | { Percentile: number } | { Formula: string };
export type Style = {
  font: { bold: boolean; italic: boolean; underline: string; strike: boolean; color: Told } & Record<string, unknown>;
  fill: { pattern: string; fg: Told; bg: Told } & Record<string, unknown>;
} & Record<string, unknown>;
type Styled = { style: Style };
type RawRule = {
  CellIs?: { op: string; a: string; b: string | null } & Styled; Expression?: { formula: string } & Styled;
  ContainsText?: { text: string } & Styled; NotContainsText?: { text: string } & Styled; BeginsWith?: { text: string } & Styled; EndsWith?: { text: string } & Styled;
  Blanks?: Styled; NoBlanks?: Styled; Errors?: Styled; NoErrors?: Styled; Duplicate?: Styled; Unique?: Styled;
  Top10?: { bottom: boolean; percent: boolean; rank: number } & Styled; AboveAverage?: { below: boolean; equal: boolean; std_dev: number } & Styled; TimePeriod?: { period: string } & Styled;
  ColorScale?: { stops: [Point, Told][] }; DataBar?: { min: Point; max: Point; color: Told; gradient: boolean; show_value: boolean }; IconSet?: { set: string };
};
export type Rule = { ranges: string[]; rule: RawRule; priority: number; /** Told by an engine that changes a rule's cells where it stands (rulesOf). */ stopIfTrue?: boolean };

/** What a rule asks of a cell: the conditions of the list, in its order, "line" parting them. */
export const conditions = [
  "blanks", "noBlanks", "containsText", "notContainsText", "beginsWith", "endsWith", "textIs", "line",
  "dateIs", "dateBefore", "dateAfter", "line",
  "greater", "greaterOrEqual", "less", "lessOrEqual", "equal", "notEqual", "between", "notBetween", "line",
  "duplicate", "unique", "line", "expression",
] as const;
export type Condition = Exclude<(typeof conditions)[number], "line"> | "kept";
export const conditionWords: Record<Condition, MessageKey> = {
  blanks: "rule.blank", noBlanks: "rule.filled", containsText: "rule.contains", notContainsText: "rule.notContains", beginsWith: "rule.begins", endsWith: "rule.ends", textIs: "rule.textIs",
  dateIs: "rule.dateIs", dateBefore: "rule.dateBefore", dateAfter: "rule.dateAfter",
  greater: "rule.greater", greaterOrEqual: "rule.greaterOrEqual", less: "rule.less", lessOrEqual: "rule.lessOrEqual", equal: "rule.equal", notEqual: "rule.notEqual",
  between: "rule.between", notBetween: "rule.notBetween", duplicate: "rule.duplicate", unique: "rule.unique", expression: "rule.expression", kept: "rule.kept",
};
/** How many values a condition is asked with. */
export const valuesOf = (condition: Condition): 0 | 1 | 2 =>
  condition === "between" || condition === "notBetween" ? 2 : ["blanks", "noBlanks", "duplicate", "unique", "kept"].includes(condition) ? 0 : 1;

export type PointKind = "min" | "max" | "num" | "percent" | "percentile" | "formula";
/** A point of a colour scale or a bar: what it stands at, its value as typed, and its colour. */
export type Stop = { kind: PointKind; value: string; colour: string };
export type Look = { bold: boolean; italic: boolean; underline: boolean; strike: boolean; text: string | null; fill: string | null };
/** What the boxes hold. */
export type Draft = {
  range: string; tab: "single" | "scale" | "bars";
  condition: Condition; values: [string, string]; look: Look;
  stops: Stop[]; bar: { colour: string; min: Stop; max: Stop; gradient: boolean };
  /** The rule it began as, whose look keeps what the boxes don't show; null for a new one. */
  from: Rule | null;
};

/** The formats offered, a fill or a colour of the letters, then the fills with letters of their own. */
export const looks: Look[] = ([
  [null, "B7E1CD"], [null, "FCE8B2"], [null, "F4C7C3"], ["0B8043", null], ["F09300", null], ["C53929", null],
  ["006100", "C6EFCE"], ["9C5700", "FFEB9C"], ["9C0006", "FFC7CE"],
] as const).map(([text, fill]) => ({ bold: false, italic: false, underline: false, strike: false, text, fill }));
/** The colour scales offered, from the least to the most. */
export const scales: string[][] = [
  ["FFFFFF", "57BB8A"], ["FFFFFF", "FFD666"], ["FFFFFF", "E67C73"], ["57BB8A", "FFFFFF"], ["FFD666", "FFFFFF"], ["E67C73", "FFFFFF"],
  ["E67C73", "FFFFFF", "57BB8A"], ["57BB8A", "FFD666", "E67C73"], ["57BB8A", "FFFFFF", "E67C73"], ["F8696B", "FFEB84", "63BE7B"],
];
export const stopsOf = (colours: string[]): Stop[] => colours.map((colour, at) => ({
  kind: at === 0 ? "min" : at === colours.length - 1 ? "max" : "percentile", value: at && at < colours.length - 1 ? "50" : "", colour }));
/** Whether two looks, or two scales, are one. */
export const alike = (one: unknown, other: unknown) => JSON.stringify(one) === JSON.stringify(other);

export const fresh = (range: string): Draft => ({
  range, tab: "single", condition: "noBlanks", values: ["", ""], look: looks[0], stops: stopsOf(scales[0]),
  bar: { colour: "638EC6", min: { kind: "min", value: "", colour: "" }, max: { kind: "max", value: "", colour: "" }, gradient: true }, from: null,
});

const hex = (rgb: number) => (rgb & 0xffffff).toString(16).padStart(6, "0").toUpperCase();
/** A theme's colour made lighter (towards white) or darker, as spreadsheets do by its lightness. */
function tinted(colour: string, by: number): string {
  if (!by) return colour;
  const parts = [0, 2, 4].map((at) => parseInt(colour.slice(at, at + 2), 16) / 255);
  const [most, least] = [Math.max(...parts), Math.min(...parts)];
  const light = (most + least) / 2;
  const next = by < 0 ? light * (1 + by) : light * (1 - by) + by;
  const span = most - least;
  const full = span === 0 ? 0 : span / (1 - Math.abs(2 * light - 1));
  const spread = full * (1 - Math.abs(2 * next - 1));
  return parts.map((part) => Math.round(255 * Math.min(1, Math.max(0, span === 0 ? next : next + ((part - light) / span) * spread))).toString(16).padStart(2, "0")).join("").toUpperCase();
}
/** The colour a told one is, in a theme's colours as the engine orders them; null for none. */
export function shownColour(told: Told | undefined, theme: string[]): string | null {
  if (!told || told === "Auto") return null;
  if ("Rgb" in told) return hex(told.Rgb);
  const [at, by] = told.Theme;
  return theme[at] ? tinted(theme[at], by / 1000) : null;
}

const lookOf = (style: Style | undefined, theme: string[]): Look => ({
  bold: Boolean(style?.font.bold), italic: Boolean(style?.font.italic), underline: Boolean(style) && style!.font.underline !== "None", strike: Boolean(style?.font.strike),
  text: shownColour(style?.font.color, theme), fill: style && style.fill.pattern !== "None" ? shownColour(style.fill.fg, theme) : null,
});
/** The kinds a told point is, by the engine's names for them and for what it takes. */
const kinds: Record<string, PointKind> = { Min: "min", Max: "max", Number: "num", Percent: "percent", Percentile: "percentile", Formula: "formula" };
function stopOf(point: Point, colour: string, { point: mark }: Ways): Stop {
  if (typeof point === "string") return { kind: kinds[point], value: "", colour };
  const [[kind, value]] = Object.entries(point);
  return { kind: kinds[kind], value: typeof value === "number" ? String(value).replace(".", mark) : value, colour };
}
const aNumber = /^[-+]?\d+(?:\.\d+)?(?:E[-+]?\d+)?$/iu;
/** What a workbook's rules are told and read back with. */
export type Ways = {
  /** Its theme's colours, as the engine orders them. */
  theme: string[];
  /** The mark before a number's fraction where the workbook has a locale of its own, else a full stop. */
  point: string;
  /** The days that numbers of rules over cells of days are (rulesOf), by the number. */
  days: Map<string, string>;
};
/** A value of a rule as it is read back in the boxes, and typed there: a word without its quotes, a formula with its "=", a number as the locale writes it. */
const written = (formula: string, { point }: Ways): string => {
  if (/^"(?:[^"]|"")*"$/u.test(formula)) return formula.slice(1, -1).replaceAll('""', '"');
  return aNumber.test(formula) ? formula.replace(".", point) : `=${formula}`;
};
/** The number typed, as the workbook's locale writes one; not a number where it is none. */
export const numberOf = (typed: string, { point }: Ways): number => {
  const plain = typed.trim().replace(point, ".");
  return aNumber.test(plain) ? Number(plain) : NaN;
};
/** A comparison with a day, where the rule is over cells of days. */
const ofDays: Partial<Record<Condition, Condition>> = { greater: "dateAfter", less: "dateBefore", equal: "dateIs", between: "between", notBetween: "notBetween" };
const operators: Record<string, Condition> = {
  Greater: "greater", GreaterOrEqual: "greaterOrEqual", Less: "less", LessOrEqual: "lessOrEqual", Equal: "equal", NotEqual: "notEqual", Between: "between", NotBetween: "notBetween",
};
const words = { ContainsText: "containsText", NotContainsText: "notContainsText", BeginsWith: "beginsWith", EndsWith: "endsWith" } as const;
const bare = { Blanks: "blanks", NoBlanks: "noBlanks", Duplicate: "duplicate", Unique: "unique" } as const;

export const styleOf = (rule: Rule): Style | undefined => (Object.values(rule.rule)[0] as Partial<Styled> | undefined)?.style;

/**
 * What an engine that tells no `stopIfTrue` of a rule doesn't take back of its look: what a file says isn't so, letters
 * that are not bold among others. A look that says such a thing is left alone there.
 */
const takenBack = (rule: Rule, style: Style) => rule.stopIfTrue !== undefined || !Object.values((style.dxf_stated ?? {}) as Record<string, unknown>).some(Boolean);

/** What the boxes hold of a rule to be changed; null for one whose parts they would lose, whose place alone changes here. */
export function draftOf(rule: Rule, ways: Ways): Draft | null {
  const style = styleOf(rule);
  return style && !takenBack(rule, style) ? null : readOf(rule, ways);
}
/** What a rule says, as the boxes would hold it; null where they have no place for all of it. */
export function readOf(rule: Rule, ways: Ways): Draft | null {
  const { theme } = ways;
  const raw = rule.rule;
  const style = styleOf(rule);
  const draft: Draft = { ...fresh(rule.ranges.join(",")), from: rule, look: style ? lookOf(style, theme) : looks[0] };
  if (raw.CellIs) {
    const { op, a, b } = raw.CellIs;
    const condition = operators[op] ?? "equal";
    const day = ofDays[condition] && ways.days.get(a);
    if (day && (b === null || ways.days.has(b))) return { ...draft, condition: ofDays[condition]!, values: [day, b === null ? "" : ways.days.get(b)!] };
    return { ...draft, condition, values: [written(a, ways), b === null ? "" : written(b, ways)] };
  }
  if (raw.Expression) return { ...draft, condition: "expression", values: [`=${raw.Expression.formula}`, ""] };
  for (const [name, condition] of Object.entries(words)) {
    const found = raw[name as keyof typeof words];
    if (found) return { ...draft, condition, values: [found.text, ""] };
  }
  for (const [name, condition] of Object.entries(bare)) if (raw[name as keyof typeof bare]) return { ...draft, condition };
  if (raw.ColorScale) return { ...draft, tab: "scale", stops: raw.ColorScale.stops.map(([point, colour]) => stopOf(point, shownColour(colour, theme) ?? "FFFFFF", ways)) };
  if (raw.DataBar) {
    const { min, max, color, gradient, show_value } = raw.DataBar;
    return show_value ? { ...draft, tab: "bars", bar: { colour: shownColour(color, theme) ?? "638EC6", min: stopOf(min, "", ways), max: stopOf(max, "", ways), gradient } } : null;
  }
  if (raw.IconSet || (raw.AboveAverage && (raw.AboveAverage.equal || raw.AboveAverage.std_dev))) return null;
  return { ...draft, condition: "kept" };
}

/** A look as the engine takes it: over the rule's own, so what the boxes don't show of it stays. */
function styled(look: Look, from: Rule | null, theme: string[]): object {
  const own = from ? styleOf(from) : undefined;
  const was = lookOf(own, theme);
  // A colour not changed stays as it was told: one of the theme's follows the theme on.
  const font = {
    ...own?.font, bold: look.bold, italic: look.italic, strike: look.strike,
    underline: look.underline ? (own && own.font.underline !== "None" ? own.font.underline : "Single") : "None",
    ...(own && look.text === was.text ? {} : { color: look.text ? `#${look.text}` : "auto" }),
  };
  const { dxf_stated, phonetic, ...kept } = own ?? ({} as Partial<Style>);
  return { ...kept, ...(from?.stopIfTrue === undefined ? {} : { dxf_stated, phonetic }), font, ...(own && look.fill === was.fill ? {} : { fill: look.fill ? `#${look.fill}` : "none" }) };
}
const numbered = (stop: Stop, ways: Ways) => ({
  type: stop.kind, ...(stop.kind === "min" || stop.kind === "max" ? {} : { value: stop.kind === "formula" ? stop.value : numberOf(stop.value, ways) }) });

/** What is still asked for before a rule can be made; null where nothing is. */
export function lacking(draft: Draft, ways: Ways): MessageKey | null {
  if (!draft.range.trim()) return "rule.needsRange";
  const points = draft.tab === "scale" ? draft.stops : draft.tab === "bars" ? [draft.bar.min, draft.bar.max] : [];
  if (points.some((stop) => stop.kind !== "min" && stop.kind !== "max" && (stop.kind === "formula" ? !stop.value.trim() : !Number.isFinite(numberOf(stop.value, ways))))) return "rule.needsNumber";
  if (draft.tab === "single" && draft.values.slice(0, valuesOf(draft.condition)).some((value) => !value.trim())) return draft.condition === "expression" ? "rule.needsFormula" : "rule.needsValue";
  return null;
}

/** The rule as the engine takes it. */
export function madeOf(draft: Draft, ways: Ways): object {
  if (draft.tab === "scale") return { type: "colorScale", stops: draft.stops.map((stop) => ({ ...numbered(stop, ways), color: `#${stop.colour}` })) };
  if (draft.tab === "bars") return { type: "dataBar", color: `#${draft.bar.colour}`, gradient: draft.bar.gradient, min: numbered(draft.bar.min, ways), max: numbered(draft.bar.max, ways) };
  const style = styled(draft.look, draft.from, ways.theme);
  const [value, value2] = draft.values;
  const { condition } = draft;
  switch (condition) {
    case "expression": return { type: "expression", formula: value, style };
    case "containsText": case "notContainsText": case "beginsWith": case "endsWith": return { type: condition, text: value, style };
    case "blanks": case "noBlanks": case "duplicate": case "unique": return { type: condition, style };
    // A word is matched as a word, though it looks like a number.
    case "textIs": return { type: "cellIs", operator: "equal", value: value.startsWith("=") ? value : `"${value.replaceAll('"', '""')}"`, style };
    case "dateIs": return { type: "cellIs", operator: "equal", value, style };
    case "dateBefore": return { type: "cellIs", operator: "less", value, style };
    case "dateAfter": return { type: "cellIs", operator: "greater", value, style };
    case "between": case "notBetween": return { type: "cellIs", operator: condition, value, value2, style };
    case "kept": return { ...keptOf(draft.from!.rule), style };
    default: return { type: "cellIs", operator: condition, value, style };
  }
}
/** A rule of a kind the list has no line for, as the engine takes it. */
function keptOf({ Top10: top, AboveAverage: average, TimePeriod: time, Errors: errors }: RawRule): object {
  if (top) return { type: "top10", bottom: top.bottom, percent: top.percent, rank: top.rank };
  if (average) return { type: "aboveAverage", below: average.below };
  if (time) return { type: "timePeriod", period: time.period };
  return { type: errors ? "errors" : "noErrors" };
}

/** What a rule says, for its line in the list. */
export function saidOfRule(rule: Rule, ways: Ways): string {
  const raw = rule.rule;
  if (raw.ColorScale) return t("rule.scale");
  if (raw.DataBar) return t("rule.bars");
  if (raw.IconSet) return t("rule.icons");
  if (raw.Top10) return t(raw.Top10.bottom ? "rule.lowest" : "rule.highest", { n: raw.Top10.percent ? `${raw.Top10.rank}%` : raw.Top10.rank });
  if (raw.AboveAverage) return t(raw.AboveAverage.below ? "rule.belowAverage" : "rule.aboveAverage");
  if (raw.TimePeriod) return t("rule.period");
  if (raw.Errors) return t("rule.errors");
  if (raw.NoErrors) return t("rule.noErrors");
  const draft = readOf(rule, ways);
  if (!draft) return t("rule.kept");
  const values = draft.values.slice(0, valuesOf(draft.condition));
  return values.length ? t("rule.said", { condition: t(conditionWords[draft.condition]), value: values.join(" – ") }) : t(conditionWords[draft.condition]);
}

type Engine = (command: string, params?: object) => Promise<unknown>;
/** The first cell of a range: "B2" of "B2:C9". */
const firstOf = (range: string) => range.split(":")[0].replaceAll("$", "");
/** A number format of days: a year, a month or a day in it, out of its quotes and brackets. */
const ofDay = (format: string) => /[yd]/iu.test(format.replace(/"[^"]*"|\[[^\]]*\]|\\./gu, "")) && !/general/iu.test(format);

/** The sheet's rules, the first to hold first, with what they are told by: the workbook's theme, and the days its numbers are where a rule's cells are days. */
export async function rulesOf(engine: Engine, theme: string[], point: string): Promise<{ rules: Rule[]; ways: Ways }> {
  const { rules = [] } = ((await engine("home.manageRules", {})) ?? {}) as { rules?: Rule[] };
  const days = new Map<string, string>();
  await Promise.all(rules.map(async ({ ranges, rule: { CellIs: rule } }) => {
    const numbers = rule ? [rule.a, rule.b].filter((one): one is string => one !== null && /^\d+$/u.test(one)) : [];
    if (!numbers.length || !ranges.length) return;
    const cell = (await engine("cell.get", { cell: firstOf(ranges[0]) }).catch(() => null)) as { style?: { num_fmt?: string } } | null;
    if (!ofDay(cell?.style?.num_fmt ?? "")) return;
    for (const one of numbers) {
      const told = (await engine("formulas.evaluate", { formula: `=TEXT(${one},"yyyy-mm-dd")` }).catch(() => null)) as { value?: unknown } | string | null;
      const day = typeof told === "string" ? told : told?.value;
      if (typeof day === "string" && /^\d{4}-\d\d-\d\d$/u.test(day)) days.set(one, day);
    }
  }));
  return { rules, ways: { theme, point, days } };
}
