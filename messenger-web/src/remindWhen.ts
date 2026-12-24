// When the words of "/remind" say a reminder comes: read from their end
// ("stand-up on Monday at 9am"), or from their start ("tomorrow at 9am to
// call"), in English and in Korean whatever language the screen speaks. A
// day that was said is never let go of: where words that point at a day are
// left unread — another language's, or a way of saying it that isn't known
// here — nothing is read at all, and the screen asks when, rather than
// remind on a day nobody meant.
import type { DayNames } from "./remindDayNames";
import type { ReminderRepeat } from "./remindersWire.generated";

export type When = { at: Date; what: string; repeat?: ReminderRepeat };

/** The hour a day alone is at, and other languages' words for days
 * (remindDayNames.ts), read only where no day was. */
export type WhenOptions = { clock?: [number, number]; names?: () => DayNames };

type Part = "dawn" | "morning" | "noon" | "afternoon" | "evening" | "night";
type Clock = { hour: number; minute: number; sure: boolean };
type Heard = {
  clock?: Clock;
  part?: Part;
  // A day, one way or another: days from today, a weekday (this week's, next
  // week's), a date, next week or month, some time from now.
  days?: number;
  weekday?: number;
  week?: "this" | "next" | "coming";
  date?: { year?: number; month?: number; day: number };
  next?: "week" | "month";
  after?: { minutes: number; days: number; months: number };
  repeat?: ReminderRepeat;
};
type Groups = Record<string, string | undefined>;
type Phrase = { back: RegExp; on: RegExp; take: (g: Groups, whole: string) => Heard | null };

const WEEKDAYS = ["sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"] as const;
const WORKDAYS = WEEKDAYS.slice(1, 6);
const MONTHS = ["jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"];
const COUNTS: Record<string, number> = {
  a: 1, an: 1, one: 1, two: 2, three: 3, four: 4, five: 5, six: 6, seven: 7, eight: 8, nine: 9, ten: 10, eleven: 11, twelve: 12,
  fifteen: 15, twenty: 20, thirty: 30, forty: 40, "forty-five": 45, fifty: 50, sixty: 60, ninety: 90,
  한: 1, 두: 2, 세: 3, 네: 4, 다섯: 5, 여섯: 6, 일곱: 7, 여덟: 8, 아홉: 9, 열: 10, 열한: 11, 열두: 12,
};
const LASTING: Record<string, number> = { 하루: 1, 이틀: 2, 사흘: 3, 나흘: 4, 열흘: 10, 보름: 15 };
const PARTS: Record<string, Part> = {
  morning: "morning", afternoon: "afternoon", evening: "evening", night: "night",
  새벽: "dawn", 아침: "morning", 오전: "morning", 점심: "noon", 낮: "noon", 오후: "afternoon", 저녁: "evening", 밤: "night",
};
// The time a part of the day alone is at.
const PART_CLOCK: Record<Part, [number, number]> = { dawn: [6, 0], morning: [9, 0], noon: [12, 0], afternoon: [15, 0], evening: [20, 0], night: [20, 0] };

const anyOf = (words: string[]) => words.sort((a, b) => b.length - a.length).join("|");
const LONG = "(?:mon|tues|wednes|thurs|fri|satur|sun)day";
const WD = `(?:${LONG}|mon|tues?|wed|thu(?:rs?)?|fri|sat|sun)`;
const WDS = `${WD}s?(?:(?:\\s*,\\s*(?:and\\s+)?|\\s+(?:and|&)\\s+|\\s*/\\s*)${WD}s?)*`;
const MONTH = "(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\\.?";
const NTH = "(?:st|nd|rd|th)";
const ONE = `(?:\\d{1,4}(?:\\.\\d)?|${anyOf(Object.keys(COUNTS).filter((word) => /^[a-z]/.test(word)))})`;
const UNIT = "(?:minutes?|mins?|months?|m|hours?|hrs?|h|days?|weeks?|years?)";
const SPAN = `(?:half\\s+an\\s+hour|${ONE}\\s*${UNIT}(?:(?:\\s*,)?\\s*(?:and\\s+)?${ONE}\\s*${UNIT})*(?:\\s+and\\s+a\\s+half)?)`;
const EVERY = "(?:every|each)";
const KDAY = "[월화수목금토일]";
const KDAYS = `${KDAY}(?:요일)?(?:\\s*(?:,|·|/|및|[와과])?\\s*${KDAY}(?:요일)?)*`;
const KONE = `(?:\\d{1,4}|${anyOf(Object.keys(COUNTS).filter((word) => /^[가-힣]/.test(word)))})`;
const KSPAN = `(?:${anyOf(Object.keys(LASTING))}|반\\s*시간|${KONE}\\s*(?:분|시간(?:\\s*반)?|일|주일|주|개월|달|년)(?:\\s*${KONE}\\s*(?:분|시간|일))*|일주일)`;
const KPART = "새벽|아침|오전|점심|낮|오후|저녁|밤";

// Where a phrase may begin: after a space, or stuck to a Korean word for a
// day before it ("내일오전 9시").
const BEGINS = "(?:^|(?<=[\\s,(])|(?<=오늘|내일|모레|요일|매일|매주|매달|매월|[주일월년달]))";
const ENDS = `(?=$|[\\s,:]|(?<=[가-힣])(?:${KPART}|\\d))`;

const phrase = (source: string, take: Phrase["take"]): Phrase => ({
  back: new RegExp(`${BEGINS}(?:${source})$`, "iu"),
  on: new RegExp(`(?:${source})${ENDS}`, "iuy"),
  take,
});

const weekdayOf = (said: string): number =>
  /^[가-힣]/.test(said) ? "일월화수목금토".indexOf(said[0]!) : WEEKDAYS.findIndex((day) => day.startsWith(said.toLowerCase().slice(0, 3)));
const weekdaysIn = (said: string): string[] => {
  const found = /[가-힣]/.test(said) ? said.replaceAll("요일", "").match(new RegExp(KDAY, "gu")) ?? [] : said.match(new RegExp(WD, "giu")) ?? [];
  const days = new Set(found.map(weekdayOf));
  return WEEKDAYS.filter((_, day) => days.has(day));
};
const monthOf = (said: string) => MONTHS.indexOf(said.toLowerCase().slice(0, 3)) + 1;
const countOf = (said: string) => COUNTS[said.toLowerCase()] ?? Number(said);

/** How long a span is: whole days and months are days on the calendar. */
function spanOf(said: string): NonNullable<Heard["after"]> | null {
  const span = { minutes: 0, days: 0, months: 0 };
  const word = said.trim().toLowerCase();
  if (/^half\s+an\s+hour$|^반\s*시간$/u.test(word)) return { ...span, minutes: 30 };
  if (LASTING[word]) return { ...span, days: LASTING[word]! };
  if (word === "일주일") return { ...span, days: 7 };
  const half = /\s+and\s+a\s+half$|시간\s*반$/u.test(word);
  for (const [, count, unit] of word.replace(/\s+and\s+a\s+half$/u, "").matchAll(new RegExp(`(${ONE}|${KONE})\\s*(${UNIT}|분|시간|일|주일|주|개월|달|년)`, "giu"))) {
    const many = countOf(count!);
    if (/^(?:m|min|mins|minutes?|분)$/u.test(unit!)) span.minutes += many;
    else if (/^(?:h|hr|시간)/u.test(unit!)) span.minutes += (many + (half ? 0.5 : 0)) * 60;
    else if (/^(?:d|일)/u.test(unit!)) span.days += many;
    else if (/^(?:w|주)/u.test(unit!)) span.days += many * 7;
    else if (/^(?:mo|개월|달)/u.test(unit!)) span.months += many;
    else span.months += many * 12;
  }
  // Half a day, or a week and a half, is no day of the calendar's.
  if (!Number.isInteger(span.days) || !Number.isInteger(span.months) || half && !span.minutes) return null;
  return span;
}

function clockOf(g: Groups): Clock | null {
  const said = g.h ?? "";
  let hour = countOf(said);
  const minute = g.past ? 30 : Number(g.m ?? 0);
  if (!(hour <= 23) || minute > 59) return null;
  const half = g.half?.toLowerCase();
  if (half && hour > 12) return null;
  if (half === "a" || half === "p") {
    hour = (hour % 12) + (half === "p" ? 12 : 0);
    return { hour, minute, sure: true };
  }
  // "09:00" and "14:00" can be read one way alone; "3" is the afternoon's.
  return { hour, minute, sure: hour > 12 || hour === 0 || said.startsWith("0") };
}
const koreanClock = (g: Groups): Heard | null => {
  const clock = clockOf(g);
  return clock && { clock, ...(g.part ? { part: PARTS[g.part] } : {}) };
};
const dateOf = (year: string | undefined, month: string | number | undefined, day: string | undefined): NonNullable<Heard["date"]> | null => {
  const date = { ...(year ? { year: Number(year.length === 2 ? `20${year}` : year) } : {}), ...(month ? { month: Number(month) } : {}), day: Number(day) };
  // The longest a month is: February's 29th comes some years.
  const longest = date.month ? new Date(date.year ?? 2028, date.month, 0).getDate() : 31;
  return date.day >= 1 && date.day <= longest && (date.month ?? 1) >= 1 && (date.month ?? 1) <= 12 ? date : null;
};
const dated = (date: NonNullable<Heard["date"]> | null, every?: string): Heard | null =>
  date && { date, ...(every ? { repeat: { frequency: date.month ? "yearly" : "monthly" } } : {}) };
const weekly = (weekdays: string[], interval = 1): Heard => ({ repeat: { frequency: "weekly", ...(interval > 1 ? { interval } : {}), ...(weekdays.length ? { weekdays } : {}) } });

const PHRASES: Phrase[] = [
  // The time of day.
  phrase("(?:(?:at|by)\\s+|@\\s*)?(?<h>\\d{1,2})(?:[:.](?<m>\\d{2}))?\\s*(?<half>[ap])\\.?\\s?m\\.?", (g) => koreanClock(g)),
  phrase("(?:(?:at|by)\\s+|@\\s*)?(?<h>\\d{1,2}):(?<m>\\d{2})에?", (g) => koreanClock(g)),
  phrase("(?:at\\s+|@\\s*)(?<h>\\d{1,2})(?:\\s*o['’]?clock)?|(?:by\\s+)?(?<o>\\d{1,2})\\s*o['’]?clock", (g) => koreanClock({ h: g.h ?? g.o })),
  phrase("(?:(?:at|by)\\s+)?(?:noon|midday)|정오에?", () => ({ clock: { hour: 12, minute: 0, sure: true } })),
  phrase("(?:(?:at|by)\\s+)?midnight|자정에?", () => ({ clock: { hour: 24, minute: 0, sure: true } })),
  phrase(`(?:(?<part>${KPART})에?\\s*)?(?<h>\\d{1,2}|열한|열두|${anyOf(["한", "두", "세", "네", "다섯", "여섯", "일곱", "여덟", "아홉", "열"])})\\s*시(?:\\s*(?<m>\\d{1,2})\\s*분|\\s*(?<past>반))?에?`, koreanClock),
  phrase(`(?<part>${KPART})에?\\s*(?<h>\\d{1,2}):(?<m>\\d{2})에?`, koreanClock),
  // A part of the day: today's, or a said day's.
  phrase("tonight|this\\s+(?:evening|night)", () => ({ days: 0, part: "night" })),
  phrase("this\\s+(?<part>morning|afternoon)", (g) => ({ days: 0, part: PARTS[g.part!.toLowerCase()] })),
  phrase("in\\s+the\\s+(?<part>morning|afternoon|evening)", (g) => ({ part: PARTS[g.part!.toLowerCase()] })),
  phrase(`(?<=(?:to(?:day|morrow)|${WD}s?|every\\s?day|weekdays?|daily|\\d(?:${NTH})?)\\s+)(?<part>morning|afternoon|evening|night)s?`, (g) => ({ part: PARTS[g.part!.toLowerCase()] })),
  phrase(`(?<=(?:오늘|내일|모레|글피|요일|매일|평일|마다|일)(?:에|마다)?\\s*)(?<part>아침|오전|점심|낮|오후|저녁|밤)(?:에|마다)?`, (g) => ({ part: PARTS[g.part!] })),
  // Some time from now.
  phrase(`in\\s+(?<span>${SPAN})|(?<later>${SPAN})\\s+(?:from\\s+(?:now|today)|later)`, (g) => {
    const after = spanOf(g.span ?? g.later!);
    return after && { after };
  }),
  phrase(`(?<span>${KSPAN})\\s*(?:후|뒤|이후|있다가|이따가)에?`, (g) => {
    const after = spanOf(g.span!);
    return after && { after };
  }),
  // A day.
  phrase("(?:on\\s+)?(?:the\\s+)?day\\s+after\\s+tomorrow|(?:내일\\s*)?모레에?", () => ({ days: 2 })),
  phrase("tomorrow|tmrw?|내일에?", () => ({ days: 1 })),
  phrase("today|오늘에?", () => ({ days: 0 })),
  phrase("글피에?", () => ({ days: 3 })),
  phrase(`(?:(?:on|by)\\s+)?(?:(?<which>this(?:\\s+coming)?|coming|next)\\s+)?(?<wd>${WD})(?:\\s+(?<of>next\\s+week))?`, (g, whole) => {
    const day = g.wd!;
    // "sat" and "sun" are words of their own unless said as days.
    if (/^(?:sat|sun)$/u.test(day) && whole === day) return null;
    const which = g.which?.toLowerCase();
    return { weekday: weekdayOf(day), ...(g.of || which === "next" ? { week: "next" as const } : which === "this" ? { week: "coming" as const } : {}) };
  }),
  phrase(`next\\s+week\\s+(?:on\\s+)?(?<wd>${WD})`, (g) => ({ weekday: weekdayOf(g.wd!), week: "next" })),
  phrase(`(?:(?<which>이번|다음|담)\\s*주\\s*)?(?<wd>${KDAY})요일에?`, (g) => ({ weekday: weekdayOf(g.wd!), ...(g.which ? { week: g.which === "이번" ? "this" as const : "next" as const } : {}) })),
  phrase("next\\s+(?<unit>week|month)", (g) => ({ next: g.unit!.toLowerCase() as "week" | "month" })),
  phrase("다음\\s*(?<unit>주|달)에?", (g) => ({ next: g.unit === "주" ? "week" : "month" })),
  phrase("다음\\s*달\\s*(?<d>\\d{1,2})일에?", (g) => {
    const date = dateOf(undefined, undefined, g.d);
    return date && { date, next: "month" };
  }),
  // A date.
  phrase(`(?<every>${EVERY}\\s+)?(?:(?:on|by)\\s+)?(?:the\\s+)?(?<mo>${MONTH})\\s+(?:the\\s+)?(?<d>\\d{1,2})${NTH}?(?:,?\\s+(?<y>20\\d{2}))?`, (g) => dated(dateOf(g.y, monthOf(g.mo!), g.d), g.every)),
  phrase(`(?<every>${EVERY}\\s+)?(?:(?:on|by)\\s+)?(?:the\\s+)?(?<d>\\d{1,2})${NTH}?\\s+(?:of\\s+)?(?<mo>${MONTH})(?:,?\\s+(?<y>20\\d{2}))?`, (g) => dated(dateOf(g.y, monthOf(g.mo!), g.d), g.every)),
  phrase(`(?:on|by)\\s+(?:the\\s+)?(?<d>\\d{1,2})${NTH}`, (g) => dated(dateOf(undefined, undefined, g.d))),
  phrase("(?:(?:on|by)\\s+)?(?<y>20\\d{2})\\s?(?<s>[-/.])\\s?(?<mo>\\d{1,2})\\s?\\k<s>\\s?(?<d>\\d{1,2})\\.?에?", (g) => dated(dateOf(g.y, g.mo, g.d))),
  phrase("(?:(?:on|by)\\s+)?(?<d>\\d{1,2})\\.\\s?(?<mo>\\d{1,2})\\.\\s?(?<y>20\\d{2})", (g) => dated(dateOf(g.y, g.mo, g.d))),
  // By slashes the month comes first, as an American writes it, where it can.
  phrase("(?:(?<on>on|by)\\s+)?(?<a>\\d{1,2})/(?<b>\\d{1,2})(?:/(?<y>20\\d{2}|\\d{2}))?", (g) => {
    const [a, b] = [Number(g.a), Number(g.b)];
    if (!g.on && !g.y && a < 13 && b < 13) return null;
    return dated(a > 12 ? dateOf(g.y, g.b, g.a) : dateOf(g.y, g.a, g.b));
  }),
  phrase("(?:(?<y>20\\d{2})년\\s*)?(?<mo>\\d{1,2})월\\s*(?<d>\\d{1,2})일에?", (g) => dated(dateOf(g.y, g.mo, g.d))),
  phrase("(?<d>\\d{1,2})일에?", (g) => dated(dateOf(undefined, undefined, g.d))),
  // Again and again.
  phrase(`${EVERY}\\s?day|daily|매일|날마다`, () => ({ repeat: { frequency: "daily" } })),
  phrase(`${EVERY}\\s+(?<part>morning|afternoon|evening|night)`, (g) => ({ repeat: { frequency: "daily" }, part: PARTS[g.part!.toLowerCase()] })),
  phrase(`${EVERY}\\s+(?:week|work(?:ing)?\\s?)day|(?:on\\s+)?weekdays|(?:매주?\\s*)?평일(?:마다|에)?`, () => weekly([...WORKDAYS])),
  phrase(`${EVERY}\\s+(?<other>other\\s+)?(?<wds>${WDS})`, (g) => weekly(weekdaysIn(g.wds!), g.other ? 2 : 1)),
  phrase(`(?:on\\s+)?(?<wds>${LONG}s(?:(?:\\s*,\\s*(?:and\\s+)?|\\s+(?:and|&)\\s+)${LONG}s)*)`, (g) => weekly(weekdaysIn(g.wds!))),
  phrase(`(?:${EVERY}\\s+|from\\s+)?(?<from>${WD})\\s*(?:-|–|to|through|thru)\\s*(?<to>${WD})|매주\\s*(?<kf>${KDAY})(?:요일)?\\s*(?:-|~|–|부터)\\s*(?<kt>${KDAY})(?:요일)?(?:까지)?`, (g) => {
    const [from, to] = [weekdayOf(g.from ?? g.kf!), weekdayOf(g.to ?? g.kt!)];
    return weekly(WEEKDAYS.filter((_, day) => (day - from + 7) % 7 <= (to - from + 7) % 7));
  }),
  phrase(`${EVERY}\\s+week|weekly|매주`, () => weekly([])),
  phrase(`${EVERY}\\s+(?:other\\s+week|(?:two|2)\\s+weeks)|fortnightly|격주(?:로|마다)?|2주(?:일)?\\s*마다`, () => weekly([], 2)),
  phrase(`(?<other>격주|2주(?:일)?\\s*마다)\\s*(?<wds>${KDAYS})(?:마다|에)?|매주\\s*(?<each>${KDAYS})(?:마다|에)?|(?<on>${KDAYS})마다`, (g) => {
    const days = g.wds ?? g.each ?? g.on!;
    return g.on && !days.endsWith("요일") ? null : weekly(weekdaysIn(days), g.other ? 2 : 1);
  }),
  phrase(`(?:of\\s+)?${EVERY}\\s+month|monthly|매[달월](?:에|마다)?`, () => ({ repeat: { frequency: "monthly" } })),
  phrase(`(?:on\\s+)?(?:the\\s+)?(?<d>\\d{1,2})${NTH}\\s+(?:day\\s+)?of\\s+${EVERY}\\s+month|${EVERY}\\s+(?<e>\\d{1,2})${NTH}(?:\\s+of\\s+the\\s+month)?|매[달월]\\s*(?<k>\\d{1,2})일(?:에|마다)?`, (g) =>
    dated(dateOf(undefined, undefined, g.d ?? g.e ?? g.k), "every")),
  phrase(`(?:on\\s+)?the\\s+last\\s+day\\s+of\\s+${EVERY}\\s+month|매[달월]\\s*(?:말일|마지막\\s*날)(?:에|마다)?`, () => dated({ day: 31 }, "every")),
  phrase(`(?:of\\s+)?${EVERY}\\s+year|yearly|annually|매년(?:마다)?`, () => ({ repeat: { frequency: "yearly" } })),
];

/** Puts together what two phrases say; null where they say it twice. */
function joined(one: Heard, other: Heard): Heard | null {
  return (Object.keys(other) as (keyof Heard)[]).some((key) => key in one) ? null : { ...one, ...other };
}

type Reading = { heard: Heard; rest: string; phrases: number } | null;

/** Reads the phrases of time a text ends with, the longest first. */
function readBack(text: string): Reading {
  let heard: Heard = {}, rest = text, phrases = 0;
  for (;;) {
    rest = rest.replace(/[\s,]+$/u, "");
    let best: { from: number; said: Heard } | null = null;
    for (const one of PHRASES) {
      const found = one.back.exec(rest);
      if (!found || best && found.index >= best.from) continue;
      const said = one.take(found.groups ?? {}, found[0]);
      if (said) best = { from: found.index, said };
    }
    if (!best) return phrases ? { heard, rest, phrases } : null;
    const more = joined(heard, best.said);
    // Said twice ("Friday or Monday"): whoever asks sees what is left.
    if (!more) return { heard, rest, phrases };
    heard = more;
    rest = rest.slice(0, best.from);
    phrases++;
  }
}

/** Reads the phrases of time a text begins with. */
function readOn(text: string): Reading {
  let heard: Heard = {}, at = 0, phrases = 0;
  for (;;) {
    at += /^[\s,]*/u.exec(text.slice(at))![0].length;
    let best: { to: number; said: Heard } | null = null;
    for (const one of PHRASES) {
      one.on.lastIndex = at;
      const found = one.on.exec(text);
      if (!found || best && at + found[0].length <= best.to) continue;
      const said = one.take(found.groups ?? {}, found[0]);
      if (said) best = { to: at + found[0].length, said };
    }
    const more = best && joined(heard, best.said);
    if (!best || !more) return phrases ? { heard, rest: text.slice(at), phrases } : null;
    heard = more;
    at = best.to;
    phrases++;
  }
}

const saysDay = (heard: Heard) => heard.days !== undefined || heard.weekday !== undefined || Boolean(heard.date ?? heard.next ?? heard.after ?? heard.repeat);

/** The hour and minute said, in hours from the day's midnight on: the night's
 * twelve and one are past it. A day's midnight is the one it begins with;
 * today's, or none's, the coming one. */
function timeOf(heard: Heard, usual: [number, number]): [number, number] {
  const { clock, part } = heard;
  if (!clock) return part ? PART_CLOCK[part] : usual;
  const { hour, minute, sure } = clock;
  if (hour === 24 && !(heard.days === 0 || !saysDay(heard))) return [0, 0];
  if (sure) return [hour, minute];
  if (part === "dawn" || part === "morning") return [hour % 12, minute];
  if (part === "night") return [hour >= 6 && hour < 12 ? hour + 12 : 24 + (hour % 12), minute];
  if (part === "noon") return [hour >= 11 ? hour : hour + 12, minute];
  if (part) return [(hour % 12) + 12, minute];
  return [hour < 7 ? hour + 12 : hour, minute];
}

/** The time it comes first; null for a day or time that is past, or that
 * never is. */
function settle(heard: Heard, now: Date, usual: [number, number]): { at: Date; repeat?: ReminderRepeat } | null {
  const [hour, minute] = timeOf(heard, usual);
  const on = (year: number, month: number, day: number) => new Date(year, month, day, hour, minute);
  const [year, month, today] = [now.getFullYear(), now.getMonth(), now.getDate()];
  const later = (at: Date) => (at > now ? { at } : null);
  // The month's day, or its last where it is shorter.
  const within = (months: number, day: number, of = month) => on(year, of + months, Math.min(day, new Date(year, of + months + 1, 0).getDate()));
  const { repeat, after, date, weekday, days, next, week } = heard;
  if (repeat) {
    if (days !== undefined || after || next || week) return null;
    const first = (made: (step: number) => Date) => {
      for (let step = 0; step < 400; step++) if (made(step) > now) return made(step);
      return null;
    };
    let at: Date | null = null, whole: ReminderRepeat = repeat;
    if (repeat.frequency === "daily" && !date && weekday === undefined) at = first((step) => on(year, month, today + step));
    if (repeat.frequency === "weekly" && !date && !(weekday !== undefined && repeat.weekdays)) {
      const on7 = repeat.weekdays ?? [WEEKDAYS[weekday ?? now.getDay()]!];
      // Every other week from today begins two weeks on.
      const from = repeat.interval === 2 && !repeat.weekdays && weekday === undefined ? 14 : 0;
      at = first((step) => {
        const day = on(year, month, today + from + step);
        return on7.includes(WEEKDAYS[new Date(year, month, today + from + step).getDay()]!) ? day : new Date(0);
      });
      whole = { ...repeat, weekdays: on7 };
    }
    if (repeat.frequency === "monthly" && weekday === undefined && !date?.month) {
      at = first((step) => within(step, date?.day ?? 1));
      whole = { ...repeat, day: date?.day ?? 1 };
    }
    if (repeat.frequency === "yearly" && weekday === undefined && date?.month && !date.year) {
      at = first((step) => new Date(year + step, date.month! - 1, Math.min(date.day, new Date(year + step, date.month!, 0).getDate()), hour, minute));
      whole = { ...repeat, month: date.month, day: date.day };
    }
    return at && { at, repeat: whole };
  }
  if (after) {
    if (days !== undefined || weekday !== undefined || date || next) return null;
    if (after.minutes) return after.days || after.months || heard.clock || heard.part ? null : { at: new Date(now.getTime() + after.minutes * 60000) };
    return later(after.months ? within(after.months, today) : on(year, month, today + after.days));
  }
  if (date) {
    if (days !== undefined || weekday !== undefined) return null;
    if (date.month) {
      const dated = (of: number) => {
        const at = on(of, date.month! - 1, date.day);
        return new Date(of, date.month! - 1, date.day).getDate() === date.day ? at : new Date(0);
      };
      if (date.year) return later(dated(date.year));
      for (let step = 0; step < 9; step++) if (dated(year + step) > now) return { at: dated(year + step) };
      return null;
    }
    for (let step = next === "month" ? 1 : 0; step < 13; step++) {
      const at = new Date(year, month + step, date.day);
      const due = on(year, month + step, date.day);
      if (at.getDate() === date.day && due > now) return { at: due };
      if (next === "month") return null;
    }
    return null;
  }
  // Weeks begin on Monday: how far today is into this one.
  const into = (now.getDay() + 6) % 7;
  if (weekday !== undefined) {
    if (days !== undefined) return null;
    const place = (weekday + 6) % 7;
    if (week === "next" || next === "week") return later(on(year, month, today - into + 7 + place));
    if (next) return null;
    if (week === "this") return later(on(year, month, today - into + place));
    const ahead = (weekday - now.getDay() + 7) % 7;
    return later(on(year, month, today + (ahead || (week === "coming" ? 0 : 7))));
  }
  if (next) return days === undefined ? later(next === "week" ? on(year, month, today - into + 7) : on(year, month + 1, 1)) : null;
  if (days !== undefined) return later(on(year, month, today + days));
  return later(on(year, month, today)) ?? later(on(year, month, today + 1));
}

// Ways of telling a day or an hour that aren't read, at the end of what is
// left: "every 3 days", "twice a week", "next weekend", "2 days before".
const UNREAD = new RegExp(
  [
    `${EVERY}\\s+(?:[\\w-]+\\s+){0,2}(?:seconds?|minutes?|mins?|hours?|days?|weekends?|weeks?|months?|quarters?|years?|${LONG})`,
    "(?:a|an|per)\\s+(?:hour|day|week|month|year)",
    "(?:this|next|last|coming)\\s+(?:week|weekend|month|quarter|year|spring|summer|fall|autumn|winter)",
    "in\\s+(?:[\\w.-]+\\s+){0,3}(?:seconds|minutes|hours|days|weeks|months|years)",
    "weekend|end\\s+of\\s+(?:the\\s+)?(?:day|week|month|quarter|year)|(?:first|last)\\s+(?:business\\s+)?day(?:\\s+of)?",
    "(?:day|week|month|hour|minute)s?\\s+(?:before|after)",
    `(?:on\\s+)?(?:${MONTH}\\s+\\d{1,2}(?:${NTH})?|\\d{1,2}(?:${NTH})?\\s+(?:of\\s+)?${MONTH})(?:,?\\s+\\d{4})?`,
    `\\d{1,2}${NTH}|\\d{1,2}/\\d{1,2}|\\d{1,2}\\.\\s?\\d{1,2}\\.(?:\\s?\\d{2,4})?|(?:1[3-9]|2\\d|3[01])\\.(?:0?[1-9]|1[0-2])`,
    "\\d{1,2}\\s*[月日号號월일]",
    "\\S*마다|매\\s*(?:시간|분|초|분기)|주말에?|(?:이번|다음)\\s*(?:주|달|해|년|분기)에?|말일|\\d+\\s*(?:분|시간|일|주|달|개월|년)\\s*(?:후|뒤|전)|요일(?:부터|까지)?|번째\\s*\\S*",
  ].map((one) => `(?:${one})`).join("|").replace(/^(.*)$/su, `(?:^|(?<=[\\s,(])|(?<=\\d))(?:$1)$`),
  "iu",
);
// What tells which of the days that were read is meant, and isn't read:
// "every third Tuesday", "the first Monday of every month".
const WHICH = new RegExp(`(?:^|[\\s,])(?:${EVERY}|(?:first|second|third|fourth|fifth|last|\\d(?:${NTH}))(?:\\s+day)?(?:\\s+of(?:\\s+the)?)?|\\S+째(?:\\s*주)?|마지막(?:\\s*주)?)$`, "iu");
const JOINING = /(?:^|[\s,])(?:and|or|on|at|by|to|until|till|from|before|after|between|the|of|every|each|with|또는|및)$|[-–~,]$/iu;

/** Whether what is left points at another day or time than was read. */
function pointsElsewhere(rest: string, heard: Heard, at: Date, now: Date, names?: () => DayNames): boolean {
  let end = rest;
  for (let cut = ""; cut !== end; ) {
    cut = end;
    end = end.replace(JOINING, "").replace(/[\s,]+$/u, "");
  }
  if (UNREAD.test(end) || UNREAD.test(rest) || readBack(end)) return true;
  if (saysDay(heard)) return WHICH.test(rest);
  // Only a time was read: no day may stand unread in the rest.
  if (/(?<![가-힣])(?:내일|모레|글피)/u.test(rest)) return true;
  const known = names?.();
  if (known?.soon?.test(rest)) return true;
  if (known?.today?.test(rest) && at.toDateString() !== now.toDateString()) return true;
  if (!known?.names?.test(rest)) return false;
  // An English day some way before the time is what it is about: "read the Friday memo at 5pm".
  return !new RegExp(`(?:${LONG}|${MONTH})\\s+(?!in$|on$|at$)[a-z]+(?:\\s+[a-z]+)?$`, "iu").test(rest);
}

/** The time said in a reminder's words, and what it is about; null when none
 * is said, or one is that isn't known for sure. */
export function whenSaid(said: string, now = new Date(), { clock = [9, 0], names }: WhenOptions = {}): When | null {
  // The spaces that hold a line together are spaces; a sentence's end is none of the time's.
  let text = said.replace(/[\u00a0\u202f]/gu, " ").trim().replace(/[!?。]+$/u, "");
  if (!/[ap]\.\s?m\.$/iu.test(text) && !/\d\.$/u.test(text)) text = text.replace(/\.+$/u, "");
  const back = readBack(text);
  let heard = back?.heard, rest = back ? back.rest : text;
  if (!heard || !saysDay(heard)) {
    // "Tomorrow at 9am to call"; or the day said first and the time last.
    const on = readOn(rest);
    const sure = on && (heard ? saysDay(on.heard) : on.heard.clock ?? on.heard.part ?? on.heard.days ?? on.heard.after ?? on.heard.repeat) !== undefined && (!heard || saysDay(on.heard));
    if (on && (sure || /^(?:to|that)\s/iu.test(on.rest.trimStart()))) {
      const whole = heard ? joined(heard, on.heard) : on.heard;
      if (!whole) return null;
      heard = whole;
      rest = on.rest.replace(/^[\s,:]+/u, "");
    }
  }
  if (!heard) return null;
  const first = settle(heard, now, clock);
  if (!first || pointsElsewhere(rest, heard, first.at, now, names)) return null;
  return { ...first, what: rest.replace(/[\s,]+$/u, "") };
}

/** Whom the words after "/remind" are for — "" for oneself ("me", or no one
 * named), else the channel or the person as written — and the rest. */
export function aimed(words: string): { whom: string; said: string } {
  const [first = ""] = words.split(/\s/u);
  const said = words.slice(first.length).trim();
  if (/^(?:me|@me|myself|나|나에게)$/iu.test(first)) return { whom: "", said };
  return /^(?:<?@|<#|#)\S/u.test(first) ? { whom: first, said } : { whom: "", said: words };
}

/** The first time one comes that comes every day, on weekdays or on a day of
 * the week (0 to 6), at a time of day. */
export function firstOf(often: string, [hour, minute]: [number, number], now = new Date()): Omit<When, "what"> {
  const heard: Heard = often === "daily" ? { repeat: { frequency: "daily" } } : weekly(often === "weekdays" ? [...WORKDAYS] : [WEEKDAYS[Number(often)]!]);
  return settle({ ...heard, clock: { hour, minute, sure: true } }, now, [hour, minute])!;
}
