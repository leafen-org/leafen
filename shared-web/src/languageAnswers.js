// Intl's answers in the languages some browsers hold nothing of (languageWriting.ts), from a table of how each is
// written. It is plain JavaScript because an app's page needs it too: a frame has an Intl of its own, so the page around
// it hands it the table with its context, and the server has this run first in the app's page (internal/appframe
// language.go, its copy written by scripts/generate-language-writing.mjs).
//
// Western digits and the Gregorian calendar, as every screen writes. Any language not written here is left alone;
// what a table doesn't say, and all of it where the table didn't come, is English.

/** The languages answered for here, by their first part; null for one whose table didn't come. */
const written = new Map();

const native = { DateTimeFormat: Intl.DateTimeFormat, NumberFormat: Intl.NumberFormat, RelativeTimeFormat: Intl.RelativeTimeFormat, ListFormat: Intl.ListFormat, DisplayNames: Intl.DisplayNames };
const ENGLISH = "en-US";
const first = (language) => language.toLowerCase().split(/[-_]/u)[0];

/** Whether the browser holds nothing of a language, or only a shell that has no names for its months. */
export function lacksLanguage(language) {
  const own = first(language);
  if (!native.DateTimeFormat.supportedLocalesOf(own).length) return true;
  return /^M\d+$/u.test(new native.DateTimeFormat(own, { month: "long", timeZone: "UTC" }).format(Date.UTC(2000, 11, 15)));
}

/** Has Intl write a language by its table from now on, or in English where the table is null. */
export function writeLanguage(language, table) {
  written.set(first(language), table ?? null);
  answerForIntl();
}

/** The table a language is written by here, to hand to a frame: { language, table }; undefined for one the browser writes itself. */
export function languageWritten(language) {
  const own = first(language);
  return written.has(own) ? { language: own, table: written.get(own) } : undefined;
}

/** The language asked for that is written here, of what a formatter is given as its locales. */
function asked(locales) {
  const wanted = Array.isArray(locales) ? locales[0] : locales;
  const own = wanted === undefined || wanted === null ? "" : first(String(wanted));
  return written.has(own) ? own : null;
}

// ---- a day and its time ----

const letters = { long: "l", short: "s", narrow: "a", numeric: "n", "2-digit": "2" };
const kinds = { E: "weekday", L: "month", y: "year", M: "month", d: "day", h: "hour", m: "minute", s: "second", a: "dayPeriod" };
const DAY = ["weekday", "year", "month", "day"];
const TIME = ["hour", "minute", "second"];
const WEEK = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const numericDay = { year: "numeric", month: "numeric", day: "numeric" };
const numericTime = { hour: "numeric", minute: "numeric", second: "numeric" };

/** What is written where nothing of a day or a time is asked: a formatter's day, and what toLocaleString and its like say. */
function filled(options, by) {
  if (options.dateStyle || options.timeStyle) return options;
  const [day, time] = [DAY.some((each) => options[each]), TIME.some((each) => options[each])];
  if (by === "format") return day || time ? options : { ...numericDay, ...options };
  if (by === "day") return day ? options : { ...numericDay, ...options };
  if (by === "time") return time ? options : { ...numericTime, ...options };
  return day || time ? options : { ...numericDay, ...numericTime, ...options };
}

/** The pattern of a day asked for by its parts or its style: "" for none asked, undefined where the table has none. */
function dayPattern(writing, options) {
  if (options.dateStyle) return writing.styles[options.dateStyle];
  return DAY.some((each) => options[each]) ? writing.dates[DAY.map((each) => letters[options[each] ?? ""] ?? "-").join("")] : "";
}

function timePattern(writing, options, cycle) {
  if (options.timeStyle && cycle === writing.cycle) return writing.timeStyles[options.timeStyle === "short" ? "short" : "medium"];
  const { hour, minute, second } = options.timeStyle ? { hour: "numeric", minute: "2-digit", ...(options.timeStyle === "short" ? {} : { second: "2-digit" }) } : options;
  if (!hour && !minute && !second) return "";
  if (!hour && !(minute && second)) return minute ? "{m}" : "{s}";
  // A minute is of two figures beside an hour, whatever was asked, and so is a second beside a minute.
  const whole = writing.times[`${cycle} ${letters[hour ?? "numeric"]}${minute ? "2" : "-"}${second ? "2" : "-"}`];
  return hour ? whole : whole?.slice(whole.indexOf("{mm}"), whole.indexOf("{ss}") + 4);
}

/** How a day and a time are parted: as the day's style has it, or as a day so written does. */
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
  // A way of writing a day the table hasn't is English's.
  if (!writing || day === undefined || time === undefined || options.era || options.dayPeriod || options.fractionalSecondDigits) {
    return new native.DateTimeFormat(ENGLISH, { ...options, calendar: "gregory", numberingSystem: "latn" });
  }
  const zoned = options.timeZoneName ?? (options.timeStyle === "long" || options.timeStyle === "full" ? "short" : undefined);
  const pattern = `${day}${day && time ? between(writing, options) : ""}${time}${zoned ? " {z}" : ""}`;
  // What the moment is in its time zone, in figures; a zone goes by its distance from UTC, as the table names none.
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

// ---- a number, how long ago, a list ----

function numberFormat(language, writing, options = {}) {
  const plain = new native.NumberFormat(writing?.numbers.lakhs ? "en-IN" : ENGLISH, { ...options, numberingSystem: "latn" });
  // An amount, a measure and a number said short stay as English has them: the table has their marks alone.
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

// ---- in Intl's place ----

let answering = false;
/** Puts the languages written here in Intl's answers: its formatters, and what a day or a number says of itself. */
function answerForIntl() {
  if (answering) return;
  answering = true;
  /** One of Intl's formatters, or for a language written here its own. */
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
  // A language's and a region's names the tables don't have: English.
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
