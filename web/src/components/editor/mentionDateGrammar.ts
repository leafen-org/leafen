import { ENGLISH_DATE_WORDS, type MentionDateWords } from "./mentionDateWords";

/**
 * A date typed after "@" in a screen language with words of its own
 * (mentionDateWords.ts), read in that language's words and English's alike:
 * "mañana", "morgen", "明天" and "tomorrow"; a weekday ("lunes", "mon"), this
 * week's from Monday, today's own next week's; "next" or "last" before or
 * after a weekday, a week on or back ("próximo lunes", "lunes próximo"),
 * alone a week from today; a month by its name with a day and a year or
 * not ("dic 15"); numbers with the language's words for a year, a month and
 * a day ("12月15日"); a day in numbers ("15/12", day first where the
 * language writes it so); a time ("15:30", "3 p. m.", "下午3"), the half of
 * the day alone its hour, 9:00 or 18:00 ("下" 下午, "p" p. m.); a day then
 * a time ("mañana a las 3 p. m.") — the text read whole. Every word may be
 * begun, letter by letter ("ma" mañana, "pró" próximo), and is read
 * without its accents and in small letters; a day's short forms are read
 * whole ("mañ", "hj"). Each place takes the first reading that fits there
 * and keeps it: "nächsten Montag" reads no date here, its "n" taken as
 * English's "next" begun (a date parser of the language may read it,
 * mentionTypedDate.ts). "now" begun reads "now"; anything else none.
 */
export type GrammarDate = { date: string; withTime: boolean } | "now" | null;

/** Today in the reader's time zone, with the time. */
export type GrammarNow = { year: number; month: number; day: number; hour: number; minute: number };

type Got<T> = { at: number; value: T } | null;
type Parser<T> = (text: string, at: number) => Got<T>;

const succeed = <T,>(value: T): Parser<T> => (_text, at) => ({ at, value });
const eof: Parser<string> = (text, at) => at === text.length ? { at, value: "" } : null;
function regex(pattern: RegExp): Parser<string> {
  const sticky = new RegExp(pattern.source, "uy");
  return (text, at) => {
    sticky.lastIndex = at;
    const found = sticky.exec(text);
    return found ? { at: at + found[0].length, value: found[0] } : null;
  };
}
const exact = (word: string): Parser<string> => (text, at) => text.startsWith(word, at) ? { at: at + word.length, value: word } : null;
function alt<T>(...parsers: Parser<T>[]): Parser<T> {
  return (text, at) => {
    for (const parser of parsers) {
      const got = parser(text, at);
      if (got) return got;
    }
    return null;
  };
}
function map<T, U>(parser: Parser<T>, change: (value: T) => U): Parser<U> {
  return (text, at) => {
    const got = parser(text, at);
    return got && { at: got.at, value: change(got.value) };
  };
}
function chain<T, U>(parser: Parser<T>, next: (value: T) => Parser<U>): Parser<U> {
  return (text, at) => {
    const got = parser(text, at);
    return got && next(got.value)(text, got.at);
  };
}
const then = <T, U>(first: Parser<T>, second: Parser<U>): Parser<U> => chain(first, () => second);
const skip = <T, U>(first: Parser<T>, second: Parser<U>): Parser<T> => chain(first, (value) => map(second, () => value));
const opt = <T,>(parser: Parser<T>): Parser<T | undefined> => (text, at) => parser(text, at) ?? { at, value: undefined };
const ahead = <T, U>(parser: Parser<T>, next: Parser<U>): Parser<T> => (text, at) => {
  const got = parser(text, at);
  return got && next(text, got.at) ? got : null;
};
const notAhead = <T, U>(parser: Parser<T>, next: Parser<U>): Parser<T> => (text, at) => {
  const got = parser(text, at);
  return got && !next(text, got.at) ? got : null;
};
function many<T>(parser: Parser<T>, least: number, most: number): Parser<T[]> {
  return (text, at) => {
    const values: T[] = [];
    let place = at;
    while (values.length < most) {
      const got = parser(text, place);
      if (!got) break;
      values.push(got.value);
      place = got.at;
    }
    return values.length >= least ? { at: place, value: values } : null;
  };
}

/** Read without accents and in small letters, as the typed text is. */
export function plainLetters(text: string) {
  return text.normalize("NFD").replace(/[̀-ͯ]/gu, "").toLowerCase();
}

// A word begun: as many of its first letters as the text has, one at least.
function begun(word: string): Parser<string> {
  const plain = plainLetters(word);
  return (text, at) => {
    let length = 0;
    while (length < plain.length && text[at + length] === plain[length]) length++;
    return length >= 1 ? { at: at + length, value: text.slice(at, at + length) } : null;
  };
}

const space = regex(/\s*/);
const digits = regex(/[0-9]+/);
const hourDigits = regex(/[0-2]?[0-9]/);
const colon = exact(":");
const range = regex(/\s*[-→~]\s*/);
const gaps = regex(/[\s,]+/);
// What may follow a word: a space, the end, a range's dash or a number.
const wordEnd = alt(regex(/\s+/), eof, range, digits);
const word = (text: string) => ahead(begun(text), wordEnd);

const ENGLISH_WEEKDAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
const ENGLISH_MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October",
  "November", "December"];

function part(language: string, options: Intl.DateTimeFormatOptions, date: number, type: string) {
  try {
    return new Intl.DateTimeFormat(language, { ...options, timeZone: "UTC" }).formatToParts(date)
      .find((each) => each.type.toLowerCase() === type)?.value ?? "";
  } catch {
    return "";
  }
}

type Names = { weekdays: string[]; months: string[]; am: string; pm: string; dayFirst: boolean; ownDigits: boolean };
const namesOf = new Map<string, Names>();

// The language's weekdays from Monday, months and the two halves of the day
// as the browser writes them, whether it writes a day before its month
// ("28.12.1990" in German, "28/12/1990" in Spanish; Arabic, in its own
// digits, never) and whether its digits are its own (Arabic's).
function languageNames(language: string): Names {
  let found = namesOf.get(language);
  if (!found) {
    const shortDate = (() => {
      try {
        return new Intl.DateTimeFormat(language === "ar" ? "ar-SA" : language, { year: "numeric", month: "numeric", day: "numeric" })
          .format(new Date(1990, 11, 28));
      } catch {
        return "";
      }
    })();
    found = {
      weekdays: ENGLISH_WEEKDAYS.map((_, index) => part(language, { weekday: "long" }, Date.UTC(2016, 10, 14 + index), "weekday")),
      months: ENGLISH_MONTHS.map((_, index) => part(language, { month: "long" }, Date.UTC(2009, index, 1), "month")),
      am: part(language, { hour: "numeric", hourCycle: "h12" }, Date.UTC(2016, 10, 13, 9), "dayperiod"),
      pm: part(language, { hour: "numeric", hourCycle: "h12" }, Date.UTC(2016, 10, 13, 19), "dayperiod"),
      dayFirst: shortDate.startsWith("28"),
      ownDigits: /^[\u0660-\u0669\u06f0-\u06f9]/u.test(shortDate),
    };
    namesOf.set(language, found);
  }
  return found;
}

const pad = (value: number) => String(value).padStart(2, "0");
const dayText = (day: Date) => `${day.getFullYear()}-${pad(day.getMonth() + 1)}-${pad(day.getDate())}`;
// A year's digits: two below 69 this century's, up to 99 the last's, four as they are.
function yearOf(text: string | undefined) {
  const value = Math.abs(parseInt(text ?? "", 10));
  return !Number.isFinite(value) ? undefined : value < 69 ? 2000 + value : value < 100 ? 1900 + value : value >= 1000 ? value : undefined;
}
function monthOf(text: string | undefined) {
  const value = Math.abs(parseInt(text ?? "", 10));
  return Number.isFinite(value) && value <= 12 ? value : undefined;
}
function dayOf(text: string | undefined) {
  const value = Math.abs(parseInt(text ?? "", 10));
  return Number.isFinite(value) && value <= 31 ? value : undefined;
}

type Time = { hour: number; minute: number; halved: boolean };

/** Reads `text` (plainLetters of what is typed) whole as a date in `language`'s words and English's, or null. */
export function readGrammarDate(text: string, words: MentionDateWords, language: string, now: GrammarNow): GrammarDate {
  const own = words, english = ENGLISH_DATE_WORDS;
  const names = languageNames(language);
  const today = new Date(now.year, now.month - 1, now.day);
  const weekday = (today.getDay() + 6) % 7 + 1;
  const shift = (days: number) => new Date(now.year, now.month - 1, now.day + days);
  const onWeekday = (target: number, weeks: number) => shift(target - weekday + 7 * weeks);
  const each = (list: readonly string[]) => list.map(word);
  const beginsEach = (list: readonly string[]) => list.map(begun);
  // A date of a month and day, this year's while it is no more than a
  // month gone, else the next's; one that is no day is none.
  const valid = (year: number, month: number, day: number) => {
    const date = new Date(year, month - 1, day);
    return date.getFullYear() === year && date.getMonth() === month - 1 && date.getDate() === day ? date : null;
  };
  const monthAgo = (() => {
    const back = new Date(now.year, now.month - 2, 1);
    const last = new Date(back.getFullYear(), back.getMonth() + 1, 0).getDate();
    return new Date(back.getFullYear(), back.getMonth(), Math.min(now.day, last), now.hour, now.minute).getTime();
  })();
  const yearFor = (month: number, day: number) => {
    const before = valid(now.year - 1, month, day), same = valid(now.year, month, day);
    return before && before.getTime() > monthAgo ? now.year - 1 : same && same.getTime() > monthAgo ? now.year : now.year + 1;
  };
  const dated = (year: number | undefined, month: number, day: number) => valid(year ?? yearFor(month, day), month, day) ?? today;

  // The half of the day: "am" or "pm" begun, or the language's own.
  const am = names.am, pm = names.pm;
  const half = alt(
    map(alt(word("am"), ...(am ? [word(am)] : [])), () => am || "am"),
    map(alt(word("pm"), ...(pm ? [word(pm)] : [])), () => pm || "pm"),
  );
  const isPm = (said: string) => Boolean(said) && plainLetters(said) === plainLetters(pm || "pm");
  const isAm = (said: string) => Boolean(said) && plainLetters(said) === plainLetters(am || "am");
  const hourFirst = chain(hourDigits, (hour) => chain(opt(colon), () => chain(opt(digits), (minute) =>
    then(space, map(opt(half), (said) => ({ hour, minute, said: said ?? "" }))))));
  const halfFirst = chain(half, (said) => then(space, chain(opt(hourDigits), (hour) => then(opt(colon),
    map(opt(digits), (minute) => ({ hour, minute, said }))))));
  const time: Parser<Time> = notAhead(chain(alt(hourFirst, halfFirst), ({ hour, minute, said }) => {
    const number = Math.abs(parseInt(hour ?? "", 10));
    const hours = Number.isFinite(number)
      ? number < 12 && isPm(said) ? number + 12 : number === 12 && isAm(said) ? 0 : number
      : isPm(said) ? 18 : 9;
    const minuteNumber = Math.abs(parseInt(minute ?? "", 10));
    const minutes = Number.isFinite(minuteNumber) ? minuteNumber > 59 ? 0 : minuteNumber : 0;
    // 24:00 is the day's first minute; a later hour none, but this minute with a half of the day said.
    if (hours === 24 && minutes === 0) return succeed({ hour: 0, minute: 0, halved: Boolean(said) });
    if (hours > 23) return said ? succeed({ hour: now.hour, minute: now.minute, halved: true }) : () => null;
    return succeed({ hour: hours, minute: minutes, halved: Boolean(said) });
  }), regex(/[./]/));
  // A time with a range after it: the second in the afternoon where only
  // the first says a half of the day and the second would come before it,
  // the first in the afternoon where only the second says so and it goes
  // past 12 hours on — but in a language with digits of its own, which
  // reads typed ones as none.
  const minutesOf = (at: Time) => at.hour * 60 + at.minute;
  const timeOrRange = chain(time, (start) => alt(
    map(then(range, time), (end): { start: Time; end?: Time } => {
      if (names.ownDigits) return { start, end };
      if (start.halved && !end.halved && minutesOf(start) > minutesOf(end) && end.hour < 12) return { start, end: { ...end, hour: end.hour + 12 } };
      if (!start.halved && end.halved && start.hour + 12 < end.hour) return { start: { ...start, hour: start.hour + 12 }, end };
      return { start, end };
    }),
    succeed<{ start: Time; end?: Time }>({ start }),
  ));

  const weekdayPairs = ENGLISH_WEEKDAYS.map((name, index) => [name, names.weekdays[index] || name] as const);
  const nextOrLast = (key: "next" | "last", weeks: number) => alt(
    map(alt(...weekdayPairs.map(([name, local], index) => map(then(then(alt(...beginsEach(english[key]), ...beginsEach(own[key])),
      space), alt(word(name), word(local))), () => index + 1))), (target) => onWeekday(target, weeks)),
    map(alt(...weekdayPairs.map(([name, local], index) => map(then(then(alt(begun(name), begun(local)), space),
      alt(...each(english[key]), ...each(own[key]))), () => index + 1))), (target) => onWeekday(target, weeks)),
  );
  const shortsAndWords = (full: "today" | "tomorrow" | "yesterday", short: "todayShort" | "tomorrowShort" | "yesterdayShort") =>
    alt(...each(english[full]), ...each(own[full]), ...english[short].map(exact), ...own[short].map(exact));
  const relative = alt(
    map(shortsAndWords("today", "todayShort"), () => today),
    map(shortsAndWords("tomorrow", "tomorrowShort"), () => shift(1)),
    map(shortsAndWords("yesterday", "yesterdayShort"), () => shift(-1)),
    nextOrLast("last", -1),
    nextOrLast("next", 1),
    alt(...weekdayPairs.map(([name, local], index) => map(alt(word(name), word(local)), () =>
      index + 1 === weekday ? shift(7) : onWeekday(index + 1, 0)))),
    map(then(then(alt(...each(english.next), ...each(own.next)), space), eof), () => shift(7)),
    map(then(then(alt(...each(english.last), ...each(own.last)), space), eof), () => shift(-7)),
  );

  const loneDigits = notAhead(digits, alt(colon, half));
  const monthName = alt(...ENGLISH_MONTHS.map((name, index) => {
    const local = names.months[index] ?? "";
    const localParser = /^\d+/u.test(local) ? local.length === 1 ? null : ahead(exact(local), wordEnd) : local ? word(local) : null;
    return map(localParser ? alt(word(name), localParser) : word(name), () => index + 1);
  }));
  const unit = (key: "year" | "month" | "day") => alt(...each(english[key]), ...each(own[key]));
  const unitPart = skip(chain(skip(loneDigits, space), (number) => alt(
    map(unit("year"), () => ({ kind: "year", number })),
    map(unit("month"), () => ({ kind: "month", number })),
    map(unit("day"), () => ({ kind: "day", number })),
  )), space);
  const unitDate = map(many(unitPart, 1, 3), (found) => {
    let year: number | undefined, month: number | undefined, day: number | undefined;
    for (const { kind, number } of found) {
      if (kind === "year") year = yearOf(number);
      else if (kind === "month") month = monthOf(number);
      else day = dayOf(number);
    }
    return dated(year, month ?? now.month, day || 1);
  });
  const namedMonthDate = chain(skip(monthName, space), (month) => chain(opt(loneDigits), (day) =>
    then(opt(alt(gaps, eof)), map(opt(loneDigits), (year) => {
      const date = dayOf(day) ?? 1;
      return dated(yearOf(year), month, date);
    }))));
  const separator = alt(exact("-"), regex(/[./]/));
  const numberDate = chain(loneDigits, (first) => then(notAhead(separator, alt(colon, half)), chain(opt(digits), (second) =>
    then(opt(alt(separator, eof)), map(opt(digits), (third) => {
      const lead = parseInt(first, 10);
      let year: number | undefined, month: number | undefined, day: number | undefined;
      if (lead > 31) [year, month, day] = [yearOf(first), monthOf(second), dayOf(third)];
      else {
        if (lead > 12 || names.dayFirst) [day, month] = [dayOf(first), monthOf(second)];
        else [month, day] = [monthOf(first), dayOf(second)];
        year = yearOf(third);
      }
      return dated(year, month ?? now.month, day ?? 1);
    })))));
  const day = alt(relative, alt(unitDate, namedMonthDate), numberDate);

  const at = then(space, then(alt(exact(english.at), exact(own.at), exact(","), succeed("")), space));
  const dayAndTime = (date: Date, at: Time) => new Date(date.getFullYear(), date.getMonth(), date.getDate(), at.hour, at.minute);
  const withTime = (moment: Date): GrammarDate => ({ date: `${dayText(moment)}T${pad(moment.getHours())}:${pad(moment.getMinutes())}`,
    withTime: true });
  const dayAlone = (date: Date): GrammarDate => ({ date: dayText(date), withTime: false });
  // A range starts at its first end, or at its second where that comes
  // first — but in a language with digits of its own as typed.
  const earlier = (start: Date, end: Date) => !names.ownDigits && start.getTime() > end.getTime() ? end : start;
  const timesOn = (date: Date, { start, end }: { start: Time; end?: Time }) =>
    end ? earlier(dayAndTime(date, start), dayAndTime(date, end)) : dayAndTime(date, start);
  const whole = alt<GrammarDate>(
    map(alt(...each(english.now), ...each(own.now)), (): GrammarDate => "now"),
    map(timeOrRange, (times) => withTime(timesOn(today, times))),
    // A day with a time and a range after them, to a time or another day;
    // in a language with digits of its own such a range reads as no date.
    chain(skip(day, at), (date) => alt<GrammarDate>(
      chain(then(at, timeOrRange), (times) => {
        if (times.end) return names.ownDigits ? () => null : succeed(withTime(timesOn(date, times)));
        const start = dayAndTime(date, times.start);
        const ranged = chain(then(range, day), (last) => map(opt(then(at, time)), (end) =>
          withTime(earlier(start, dayAndTime(last, end ?? { hour: 0, minute: 0, halved: false })))));
        return names.ownDigits ? succeed(withTime(start)) : alt(ranged, succeed(withTime(start)));
      }),
      map(then(range, day), (last) => dayAlone(earlier(date, last))),
      succeed(dayAlone(date)),
    )),
  );
  const read = skip(skip(skip(whole, opt(range)), opt(gaps)), eof)(text, 0);
  return read ? read.value : null;
}
