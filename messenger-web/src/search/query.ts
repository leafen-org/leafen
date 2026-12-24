// What a search asks is one line of words and modifiers (from:, in:, has: …),
// typed by hand or turned on by a filter alike: the filters read the line and
// write it, and the server reads it (search.messages).
const PIECE = /-?"[^"]*"|\S+/g;
export const MODIFIERS = ["from", "to", "with", "in", "has", "hasmy", "is", "type", "before", "after", "on", "during"] as const;
export type Modifier = (typeof MODIFIERS)[number];
export type Piece = { raw: string; modifier?: Modifier; value: string };

export function pieces(line: string): Piece[] {
  return (line.match(PIECE) ?? []).map((raw) => {
    const found = /^([a-z]+):(.+)$/i.exec(raw);
    const modifier = found ? MODIFIERS.find((one) => one === found[1]!.toLowerCase()) : undefined;
    return modifier ? { raw, modifier, value: found![2]! } : { raw, value: raw };
  });
}

/** The words of a line, without its modifiers. */
export const wordsOf = (line: string) => pieces(line).filter((one) => !one.modifier).map((one) => one.raw).join(" ");

/** The values a line gives a modifier. */
export const valuesOf = (line: string, modifier: Modifier) => pieces(line).filter((one) => one.modifier === modifier).map((one) => one.value);

export const asks = (line: string, modifier: Modifier, value: string) => valuesOf(line, modifier).includes(value);

/** A line without any of some modifiers. */
export const without = (line: string, modifiers: readonly Modifier[]) =>
  pieces(line).filter((one) => !one.modifier || !modifiers.includes(one.modifier)).map((one) => one.raw).join(" ");

/** A line with a modifier turned on, or off where it was on. */
export function turned(line: string, modifier: Modifier, value: string): string {
  const all = pieces(line);
  const rest = all.filter((one) => one.modifier !== modifier || one.value !== value).map((one) => one.raw);
  return (rest.length < all.length ? rest : [...rest, `${modifier}:${value}`]).join(" ");
}

/** A section of the reader's sidebar as a line names it: in:<!section^L…>. */
export const sectionSaid = (id: string) => `<!section^${id}>`;
/** The section a value names. */
export const sectionIn = (value: string) => /^<!section\^([^>|]+)>$/.exec(value)?.[1];

/** How a line's modifiers are said to its reader: people, channels
 * and sections by name, a channel with its "#" (hash) or without, beside the
 * mark a piece shows; and the values said in the screen's words (said). */
export type Saying = {
  names: Record<string, string>; channel: (id: string) => string; section: (id: string) => string;
  said?: (modifier: Modifier, value: string) => string | undefined; hash?: boolean;
};

/** A line as its reader reads it: "s290 in:#새-채널 is:스레드". */
export function shownLine(line: string, saying: Saying): string {
  return pieces(line).map((one) => (one.modifier ? `${one.modifier}:${shownValue(one.modifier, one.value, saying)}` : one.raw)).join(" ");
}

export function shownValue(modifier: Modifier, value: string, saying: Saying): string {
  const said = saying.said?.(modifier, value);
  if (said) return said;
  const section = sectionIn(value);
  if (section) return saying.section(section);
  const named = /^<([@#])([^>|]+)/.exec(value);
  if (!named) return saying.hash === false && modifier === "in" ? value.replace(/^#/, "") : value;
  return named[1] === "@" ? `@${saying.names[named[2]!] ?? named[2]}` : `${saying.hash === false ? "" : "#"}${saying.channel(named[2]!) || named[2]}`;
}

const DATES: readonly Modifier[] = ["before", "after", "on", "during"];
export type When = "" | "today" | "yesterday" | "days7" | "days30" | "months12" | "years3";
export const WHENS: readonly When[] = ["", "today", "yesterday", "days7", "days30", "months12", "years3"];

/** A day as a modifier names it. */
export const dayOf = (at: Date) => `${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, "0")}-${String(at.getDate()).padStart(2, "0")}`;

const daysFrom = (years: number, months: number, days: number) => {
  const now = new Date();
  return dayOf(new Date(now.getFullYear() + years, now.getMonth() + months, now.getDate() + days));
};

function whenLine(when: When): string {
  if (when === "") return "";
  if (when === "today" || when === "yesterday") return `on:${when}`;
  const since = when === "days7" ? daysFrom(0, 0, -7) : when === "days30" ? daysFrom(0, 0, -30) : when === "months12" ? daysFrom(0, -12, 0) : daysFrom(-3, 0, 0);
  return `before:${daysFrom(0, 0, 1)} after:${since}`;
}

/** The days a line keeps to: one of the spans offered, or undefined for
 * days of the reader's own (daysOf). */
export function whenOf(line: string): When | undefined {
  const asked = pieces(line).filter((one) => one.modifier && DATES.includes(one.modifier)).map((one) => one.raw).sort().join(" ");
  return WHENS.find((when) => whenLine(when).split(" ").sort().join(" ") === asked);
}

/** The days a line keeps to, as written: "after:2026-01-01". */
export const daysOf = (line: string) => pieces(line).filter((one) => one.modifier && DATES.includes(one.modifier)).map((one) => one.raw).join(" ");

/** A line keeping to other days. */
export const withDays = (line: string, days: string) => [without(line, DATES), days].filter(Boolean).join(" ");
export const withWhen = (line: string, when: When) => withDays(line, whenLine(when));
