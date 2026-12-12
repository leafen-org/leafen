// A day written as the person writes days: their date format in Leafen's
// settings, which Leafen hands every app as it connects (context.dateFormat,
// with its words for days near today in context.dateWords), in the person's
// language, with Western digits, the way Leafen's own screens write it.

/**
 * The day in the person's date format: "full" (December 10, 2026; the format
 * where Leafen didn't say), "short" (Dec 10), "month_day_year" (12/10/2026),
 * "day_month_year" (10/12/2026), "year_month_day" (2026/12/10) or "relative",
 * which names today, yesterday and tomorrow, a weekday of this week and of the
 * weeks either side (weeks from Monday) in Leafen's words, and writes the full
 * date beyond.
 */
export function formatDay(day, context, today = new Date()) {
  const locale = westernDigits(context?.locale);
  const two = (value) => String(value).padStart(2, "0");
  const [year, month, date] = [day.getFullYear(), day.getMonth() + 1, day.getDate()];
  switch (context?.dateFormat) {
    case "short": {
      // The month as the language abbreviates it, a space, then the day, in that order in every language.
      const parts = new Intl.DateTimeFormat(locale, { month: "short", day: "numeric" }).formatToParts(day);
      const shortMonth = parts.find((part) => part.type === "month")?.value;
      const shortDay = parts.find((part) => part.type === "day")?.value;
      return shortMonth && shortDay ? `${shortMonth} ${shortDay}` : parts.map((part) => part.value).join("");
    }
    case "month_day_year": return `${two(month)}/${two(date)}/${year}`;
    case "day_month_year": return `${two(date)}/${two(month)}/${year}`;
    case "year_month_day": return `${year}/${two(month)}/${two(date)}`;
    case "relative": {
      const near = context.dateWords ? nearDay(day, today, locale, context.dateWords) : null;
      if (near) return near;
    }
  }
  return fullDay(day, context);
}

/** The full date, with its weekday when asked ("Thursday, December 10, 2026"). */
export function fullDay(day, context, weekday = false) {
  return new Intl.DateTimeFormat(westernDigits(context?.locale),
    { year: "numeric", month: "long", day: "numeric", ...(weekday ? { weekday: "long" } : {}) }).format(day);
}

// A day's name near today: today, yesterday, tomorrow, a weekday of this week, of next or last week; null beyond.
function nearDay(day, today, locale, words) {
  const midnight = (at) => Date.UTC(at.getFullYear(), at.getMonth(), at.getDate());
  const days = Math.round((midnight(day) - midnight(today)) / 86_400_000);
  if (days === 0) return words.today;
  if (days === -1) return words.yesterday;
  if (days === 1) return words.tomorrow;
  const monday = (at) => midnight(at) - ((at.getDay() + 6) % 7) * 86_400_000;
  const weeks = Math.round((monday(day) - monday(today)) / (7 * 86_400_000));
  const weekday = new Intl.DateTimeFormat(locale, { weekday: "long" }).format(day);
  if (weeks === 0) return weekday;
  if (weeks === 1) return String(words.nextWeekday ?? "").replace("{{weekday}}", weekday);
  if (weeks === -1) return String(words.lastWeekday ?? "").replace("{{weekday}}", weekday);
  return null;
}

// The locale with Western digits, as Leafen writes dates in every language.
function westernDigits(locale) {
  try {
    if (new Intl.DateTimeFormat(locale).resolvedOptions().numberingSystem === "latn") return locale;
    return new Intl.Locale(locale, { numberingSystem: "latn" }).toString();
  } catch {
    return "en";
  }
}
