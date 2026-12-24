// The words languages have for today, for the days after it and for the days
// of the week and the months, as the browser knows them: a reminder's words
// are read in English and Korean alone (remindWhen.ts), and a day said in
// another language is to be known for one, never let go of.
const anyOf = (words: string[]) => words.sort((a, b) => b.length - a.length).join("|");

export type DayNames = { today: RegExp | null; soon: RegExp | null; names: RegExp | null };
const known = new Map<string, DayNames>();

/** The words of the languages for today, for the days after it, and for the
 * days of the week and months, as the browser knows them. */
export function dayNamesIn(languages: readonly string[]): DayNames {
  const key = languages.join();
  const before = known.get(key);
  if (before) return before;
  const today = new Set<string>(), soon = new Set<string>(), names = new Set<string>();
  for (const language of languages) {
    try {
      const away = new Intl.RelativeTimeFormat(language, { numeric: "auto" });
      today.add(away.format(0, "day"));
      for (const [many, unit] of [[1, "day"], [2, "day"], [1, "week"], [1, "month"]] as const) soon.add(away.format(many, unit));
      // A month beside its day, as a date says it.
      const date = new Intl.DateTimeFormat(language, { weekday: "long", month: "long", day: "numeric", timeZone: "UTC" });
      for (let at = 0; at < 12; at++) {
        for (const one of date.formatToParts(new Date(Date.UTC(2024, at, 1 + at)))) if (one.type === "month" || one.type === "weekday") names.add(one.value);
      }
    } catch {
      // A browser that doesn't know the language knows none of its words.
    }
  }
  // A word with a number in it ("in 2 days", "3月") is told by the number;
  // one of several words is written together too ("i morgon", "imorgon").
  const words = (set: Set<string>) => [...set].filter((word) => word.length > 1 && !/\p{N}/u.test(word)).map((word) => word.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&").replace(/\s+/gu, "\\s*"));
  // Scripts that write no spaces between words have a word anywhere.
  const packed = /[\p{sc=Han}\p{sc=Hira}\p{sc=Kana}\p{sc=Thai}\p{sc=Khmer}\p{sc=Myanmar}]/u;
  const anywhere = (set: Set<string>, after: (spaced: boolean) => string) => {
    const all = words(set), spaced = all.filter((word) => !packed.test(word)), run = all.filter((word) => packed.test(word));
    const sources = [
      ...(spaced.length ? [`(?<![\\p{L}\\p{M}])(?:${anyOf(spaced)})${after(true)}`] : []),
      ...(run.length ? [`(?:${anyOf(run)})${after(false)}`] : []),
    ];
    return sources.length ? new RegExp(sources.join("|"), "iu") : null;
  };
  const whole = (spaced: boolean) => (spaced ? "(?![\\p{L}\\p{M}'’])" : "");
  const found: DayNames = {
    today: anywhere(today, whole),
    soon: anywhere(soon, whole),
    // Right before the time, or a short word or two away from it ("Montag um 9:00").
    names: anywhere(names, (spaced) => (spaced ? "\\.?(?:\\s+[\\p{L}\\p{M}'’.]{1,5}|(?:\\s+[\\p{L}\\p{M}'’.]{1,3}){2})?$" : "\\S{0,3}$")),
  };
  known.set(key, found);
  return found;
}
