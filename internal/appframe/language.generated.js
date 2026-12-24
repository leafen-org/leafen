// Leafen: days, times, lists and numbers in a language this browser holds nothing of. Written by scripts/generate-language-writing.mjs from shared-web/src/languageAnswers.js.
(() => {
const written = new Map();
const native = { DateTimeFormat: Intl.DateTimeFormat, NumberFormat: Intl.NumberFormat, RelativeTimeFormat: Intl.RelativeTimeFormat, ListFormat: Intl.ListFormat, DisplayNames: Intl.DisplayNames };
const ENGLISH = "en-US";
const first = (language) => language.toLowerCase().split(/[-_]/u)[0];
function lacksLanguage(language) {
  const own = first(language);
  if (!native.DateTimeFormat.supportedLocalesOf(own).length) return true;
  return /^M\d+$/u.test(new native.DateTimeFormat(own, { month: "long", timeZone: "UTC" }).format(Date.UTC(2000, 11, 15)));
}
function writeLanguage(language, table) {
  written.set(first(language), table ?? null);
  answerForIntl();
}
function languageWritten(language) {
  const own = first(language);
  return written.has(own) ? { language: own, table: written.get(own) } : undefined;
}
function asked(locales) {
  const wanted = Array.isArray(locales) ? locales[0] : locales;
  const own = wanted === undefined || wanted === null ? "" : first(String(wanted));
  return written.has(own) ? own : null;
}
const letters = { long: "l", short: "s", narrow: "a", numeric: "n", "2-digit": "2" };
const kinds = { E: "weekday", L: "month", y: "year", M: "month", d: "day", h: "hour", m: "minute", s: "second", a: "dayPeriod" };
const DAY = ["weekday", "year", "month", "day"];
const TIME = ["hour", "minute", "second"];
const WEEK = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const numericDay = { year: "numeric", month: "numeric", day: "numeric" };
const numericTime = { hour: "numeric", minute: "numeric", second: "numeric" };
function filled(options, by) {
  if (options.dateStyle || options.timeStyle) return options;
  const [day, time] = [DAY.some((each) => options[each]), TIME.some((each) => options[each])];
  if (by === "format") return day || time ? options : { ...numericDay, ...options };
  if (by === "day") return day ? options : { ...numericDay, ...options };
  if (by === "time") return time ? options : { ...numericTime, ...options };
  return day || time ? options : { ...numericDay, ...numericTime, ...options };
}
function dayPattern(writing, options) {
  if (options.dateStyle) return writing.styles[options.dateStyle];
  return DAY.some((each) => options[each]) ? writing.dates[DAY.map((each) => letters[options[each] ?? ""] ?? "-").join("")] : "";
}
function timePattern(writing, options, cycle) {
  if (options.timeStyle && cycle === writing.cycle) return writing.timeStyles[options.timeStyle === "short" ? "short" : "medium"];
  const { hour, minute, second } = options.timeStyle ? { hour: "numeric", minute: "2-digit", ...(options.timeStyle === "short" ? {} : { second: "2-digit" }) } : options;
  if (!hour && !minute && !second) return "";
  if (!hour && !(minute && second)) return minute ? "{m}" : "{s}";
  const whole = writing.times[`${cycle} ${letters[hour ?? "numeric"]}${minute ? "2" : "-"}${second ? "2" : "-"}`];
  return hour ? whole : whole?.slice(whole.indexOf("{mm}"), whole.indexOf("{ss}") + 4);
}
function between(writing, options) {
  if (options.dateStyle) return writing.glue[options.dateStyle];
  const month = letters[options.month ?? ""] ?? "n";
  return writing.glue[`${letters[options.weekday ?? ""] ?? "-"}${"ls".includes(month) ? month : "n"}`] ?? writing.glue["-n"];
}
function dateFormat(language, writing, given, by = "format") {
  const options = filled(given, by);
  const zone = options.timeZone;
  const twelve = options.hour12 ?? ["h11", "h12"].includes(options.hourCycle ?? writing?.cycle ?? "h12");
  const cycle = twelve ? "h12" : "h23";
  const [day, time] = writing ? [dayPattern(writing, options), timePattern(writing, options, cycle)] : [];
  if (!writing || day === undefined || time === undefined || options.era || options.dayPeriod || options.fractionalSecondDigits) {
    return new native.DateTimeFormat(ENGLISH, { ...options, calendar: "gregory", numberingSystem: "latn" });
  }
  const zoned = options.timeZoneName ?? (options.timeStyle === "long" || options.timeStyle === "full" ? "short" : undefined);
  const pattern = `${day}${day && time ? between(writing, options) : ""}${time}${zoned ? " {z}" : ""}`;
  const figures = new native.DateTimeFormat(ENGLISH, { timeZone: zone, calendar: "gregory", numberingSystem: "latn", hourCycle: "h23", weekday: "short", ...numericDay, ...numericTime });
  const offset = zoned && new native.DateTimeFormat(ENGLISH, { timeZone: zone, timeZoneName: zoned.startsWith("long") ? "longOffset" : "shortOffset" });
  const read = (at) => Object.fromEntries(figures.formatToParts(at).map(({ type, value }) => [type, value]));
  const partsBy = (pattern, at, until) => {
    const [from, to] = [read(at), until === undefined ? null : read(until)];
    return pattern.split(/(\{[^}]+\})/u).filter(Boolean).map((piece) => {
      if (!piece.startsWith("{")) return { type: "literal", value: piece, source: "shared" };
      const later = piece.endsWith("'}");
      const now = later && to ? to : from;
      const letter = piece[1];
      const source = later ? "endRange" : to ? "startRange" : "shared";
      if (letter === "z") return { type: "timeZoneName", value: (offset || figures).formatToParts(at).find(({ type }) => type === "timeZoneName")?.value ?? "", source };
      const type = kinds[letter];
      if ("ELa".includes(letter)) {
        const index = letter === "E" ? WEEK.indexOf(now.weekday) : letter === "L" ? Number(now.month) - 1 : Number(now.hour) < 12 ? 0 : 1;
        return { type, value: writing.names[Number.parseInt(piece.slice(2), 10)][index], source };
      }
      const long = piece[2] === letter;
      const said = letter === "h" && twelve ? String(Number(now.hour) % 12 || 12) : String(Number(now[type]));
      return { type, value: letter === "y" ? (long ? said.slice(-2) : said) : long ? said.padStart(2, "0") : said, source };
    });
  };
  const plain = ({ type, value }) => ({ type, value });
  const formatToParts = (at) => partsBy(pattern, at).map(plain);
  const format = (at) => partsBy(pattern, at).map(({ value }) => value).join("");
  const rangeParts = (start, end) => {
    if (format(start) === format(end)) return partsBy(pattern, start);
    const [from, to] = [read(start), read(end)];
    const apart = from.year !== to.year ? "y" : from.month !== to.month ? "M" : "d";
    const range = !time && !options.dateStyle && !zoned ? writing.ranges[`${DAY.map((each) => letters[options[each] ?? ""] ?? "-").join("")} ${apart}`] : undefined;
    if (range) return partsBy(range, start, end);
    return [...partsBy(pattern, start).map((part) => ({ ...part, source: "startRange" })), { type: "literal", value: " – ", source: "shared" },
      ...partsBy(pattern, end).map((part) => ({ ...part, source: "endRange" }))];
  };
  const { timeZone } = figures.resolvedOptions();
  const rest = { ...options };
  delete rest.hour12;
  delete rest.hourCycle;
  return {
    format, formatToParts,
    formatRange: (start, end) => rangeParts(start, end).map(({ value }) => value).join(""),
    formatRangeToParts: rangeParts,
    resolvedOptions: () => ({ ...rest, locale: language, calendar: "gregory", numberingSystem: "latn", timeZone, ...(time ? { hourCycle: cycle, hour12: twelve } : {}) }),
  };
}
function numberFormat(language, writing, options = {}) {
  const plain = new native.NumberFormat(writing?.numbers.lakhs ? "en-IN" : ENGLISH, { ...options, numberingSystem: "latn" });
  if (!writing || !["decimal", "percent"].includes(options.style ?? "decimal") || (options.notation ?? "standard") !== "standard") return plain;
  const { group, decimal } = writing.numbers;
  const own = (parts) => parts.map((part) => (part.type === "group" ? { ...part, value: group } : part.type === "decimal" ? { ...part, value: decimal } : part));
  const formatToParts = (value) => own(plain.formatToParts(value));
  return {
    formatToParts, format: (value) => formatToParts(value).map(({ value }) => value).join(""),
    resolvedOptions: () => ({ ...plain.resolvedOptions(), locale: language }),
  };
}
function agoFormat(language, writing, options = {}) {
  if (!writing) return new native.RelativeTimeFormat(ENGLISH, options);
  const plural = new Intl.PluralRules(language);
  const numbers = numberFormat(language, writing);
  const formatToParts = (value, unit) => {
    const said = writing.relative[unit.replace(/s$/u, "")];
    if (!said) throw new RangeError(`Invalid unit argument for format() '${unit}'`);
    const named = options.numeric === "auto" ? said.named[String(value)] : undefined;
    if (named !== undefined) return [{ type: "literal", value: named }];
    const words = value < 0 || Object.is(value, -0) ? said.past : said.future;
    const line = words[plural.select(Math.abs(value))] ?? words.other;
    return line.split(/(\{n\})/u).filter(Boolean).flatMap((piece) => (piece === "{n}" ? numbers.formatToParts(Math.abs(value)) : [{ type: "literal", value: piece }]));
  };
  return {
    formatToParts, format: (value, unit) => formatToParts(value, unit).map(({ value }) => value).join(""),
    resolvedOptions: () => ({ locale: language, style: options.style ?? "long", numeric: options.numeric ?? "always", numberingSystem: "latn" }),
  };
}
function listFormat(language, writing, options = {}) {
  const { type = "conjunction", style = "long" } = options;
  const [pair, start, middle, end] = writing?.lists[`${type} ${style}`] ?? [];
  if (pair === undefined) return new native.ListFormat(ENGLISH, options);
  const formatToParts = (list) => {
    const things = [...list];
    return things.flatMap((value, at) => [
      ...(at ? [{ type: "literal", value: things.length === 2 ? pair : at === 1 ? start : at === things.length - 1 ? end : middle }] : []), { type: "element", value }]);
  };
  return {
    formatToParts, format: (list) => formatToParts(list).map(({ value }) => value).join(""), resolvedOptions: () => ({ locale: language, type, style }),
  };
}
let answering = false;
function answerForIntl() {
  if (answering) return;
  answering = true;
  const standIn = (formatter, own) => {
    const answered = ([locales, options]) => {
      const language = asked(locales);
      return language === null ? null : own(language, written.get(language) ?? null, options ?? {});
    };
    const supportedLocalesOf = (locales) => [locales].flat().flatMap((each) => (asked(each) ? [String(each)] : formatter.supportedLocalesOf(each)));
    return new Proxy(formatter, {
      apply: (target, self, given) => answered(given) ?? Reflect.apply(target, self, given),
      construct: (target, given, as) => answered(given) ?? Reflect.construct(target, given, as),
      get: (target, key) => (key === "supportedLocalesOf" ? supportedLocalesOf : Reflect.get(target, key)),
    });
  };
  const put = (name, value) => Object.defineProperty(Intl, name, { value, configurable: true, writable: true, enumerable: false });
  put("DateTimeFormat", standIn(native.DateTimeFormat, dateFormat));
  put("NumberFormat", standIn(native.NumberFormat, numberFormat));
  put("RelativeTimeFormat", standIn(native.RelativeTimeFormat, agoFormat));
  put("ListFormat", standIn(native.ListFormat, listFormat));
  put("DisplayNames", standIn(native.DisplayNames, (language, writing, options) => new native.DisplayNames("en", options)));
  const say = (of, name, own) => {
    const said = Reflect.get(of, name);
    Object.defineProperty(of, name, {
      configurable: true, writable: true, enumerable: false,
      value: function (...given) {
        const language = asked(given[0]);
        return language === null ? said.apply(this, given) : own(this, language, written.get(language) ?? null, given[1] ?? {});
      },
    });
  };
  const day = (by) => (self, language, writing, options) =>
    (Number.isNaN(self.getTime()) ? "Invalid Date" : dateFormat(language, writing, options, by).format(self));
  say(Date.prototype, "toLocaleDateString", day("day"));
  say(Date.prototype, "toLocaleTimeString", day("time"));
  say(Date.prototype, "toLocaleString", day("both"));
  say(Number.prototype, "toLocaleString", (self, language, writing, options) => numberFormat(language, writing, options).format(Number(self)));
}
addEventListener("message", ({ source, data }) => {
  if (source !== window.parent || typeof data !== "object" || typeof data?.writing?.language !== "string") return;
  const { language, table } = data.writing;
  delete data.writing;
  writeLanguage(language, table);
});
})();
