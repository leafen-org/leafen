// A cell's number format, as the workbook writes it ("#,##0.00;[Red]-#,##0.00"),
// written as an OpenDocument data style: its sections each a style of their
// own, the first ones applied by the conditions the format puts them under,
// as the program shows positive, negative and zero values and words.
import { oldPalette } from "./xlsxLooks";
import { escaped } from "./odsText";

/** The formats a workbook names by number alone, as the program writes them out. */
const builtin: Record<number, string> = {
  0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00", 9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??", 14: "yyyy-mm-dd",
  15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy", 18: "h:mm AM/PM", 19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss", 22: "yyyy-mm-dd h:mm",
  27: 'yyyy"년" mm"월" dd"일"', 28: "mm-dd", 29: "mm-dd", 30: "mm-dd-yy", 31: 'yyyy"년" mm"월" dd"일"', 32: 'h"시" mm"분"', 33: 'h"시" mm"분" ss"초"',
  34: "yyyy-mm-dd", 35: "yyyy-mm-dd", 36: 'yyyy"년" mm"월" dd"일"', 37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)", 39: "#,##0.00;(#,##0.00)",
  40: "#,##0.00;[Red](#,##0.00)", 45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@", 50: 'yyyy"년" mm"월" dd"일"', 51: "mm-dd",
  52: "mm-dd", 53: "mm-dd", 54: "mm-dd", 55: 'h"시" mm"분"', 56: 'h"시" mm"분" ss"초"', 57: 'yyyy"년" mm"월" dd"일"', 58: "mm-dd",
};

/** A cell format's number format, by its number and the code the workbook gives it. */
export const formatOf = (id: number, code: string | null): string => code ?? builtin[id] ?? "General";

export type Kind = "float" | "percentage" | "date" | "time" | "text";
export type DataStyle = { kind: Kind; xml: string };

const colourNames: Record<string, number> = { black: 0, white: 0xffffff, red: 0xff0000, green: 0x00ff00, blue: 0x0000ff, yellow: 0xffff00, magenta: 0xff00ff, cyan: 0x00ffff };
const languages: Record<string, [string, string]> = { "412": ["ko", "KR"], "409": ["en", "US"], "411": ["ja", "JP"], "804": ["zh", "CN"], "404": ["zh", "TW"] };
const hex = (rgb: number) => `#${rgb.toString(16).padStart(6, "0")}`;

type Token =
  | { t: "text"; v: string } | { t: "digit"; v: string } | { t: "point" } | { t: "comma" } | { t: "percent" } | { t: "exp"; v: string }
  | { t: "slash" } | { t: "at" } | { t: "fill"; v: string } | { t: "general" } | { t: "date"; v: string } | { t: "ampm" };
type Section = { tokens: Token[]; colour?: number; condition?: string; language?: [string, string]; elapsed: boolean; date: boolean };

/** The format's sections: split at semicolons outside quotes and brackets. */
function sectionsOf(code: string): string[] {
  const sections: string[] = [];
  let now = "";
  for (let at = 0; at < code.length; at += 1) {
    const letter = code[at];
    if (letter === '"') {
      const end = code.indexOf('"', at + 1);
      const to = end < 0 ? code.length : end;
      now += code.slice(at, to + 1);
      at = to;
    } else if (letter === "\\" || letter === "_" || letter === "*") {
      now += code.slice(at, at + 2);
      at += 1;
    } else if (letter === "[") {
      const end = code.indexOf("]", at);
      const to = end < 0 ? code.length : end;
      now += code.slice(at, to + 1);
      at = to;
    } else if (letter === ";") {
      sections.push(now);
      now = "";
    } else now += letter;
  }
  return [...sections, now];
}

/** A section read into what it shows. */
function sectionOf(code: string): Section {
  const section: Section = { tokens: [], elapsed: false, date: false };
  const bare = code.replace(/"[^"]*"|\\.|_.|\*./gu, "").replace(/\[[^\]]*\]/gu, (inside) => (/^\[(h+|m+|s+)\]$/iu.test(inside) ? "h" : ""));
  section.date = /[ymdhs]|AM\/PM|A\/P|a{3}|오전\/오후/iu.test(bare.replace(/E[+-]/gu, "").replace(/general/iu, ""));
  const text = (value: string) => {
    const last = section.tokens[section.tokens.length - 1];
    if (last?.t === "text") last.v += value;
    else section.tokens.push({ t: "text", v: value });
  };
  for (let at = 0; at < code.length; at += 1) {
    const letter = code[at];
    const rest = code.slice(at);
    if (letter === '"') {
      const end = code.indexOf('"', at + 1);
      const to = end < 0 ? code.length : end;
      text(code.slice(at + 1, to));
      at = to;
    } else if (letter === "\\") text(code[(at += 1)] ?? "");
    else if (letter === "_") (at += 1, text(" "));
    else if (letter === "*") section.tokens.push({ t: "fill", v: code[(at += 1)] ?? " " });
    else if (letter === "[") {
      const end = code.indexOf("]", at);
      const inside = code.slice(at + 1, end < 0 ? code.length : end);
      at = end < 0 ? code.length : end;
      const named = colourNames[inside.toLowerCase()];
      const numbered = /^color\s*(\d+)$/iu.exec(inside);
      if (named !== undefined) section.colour = named;
      else if (numbered) section.colour = oldPalette[Number(numbered[1]) + 7] ?? 0;
      else if (/^[<>=]/u.test(inside)) section.condition = inside.replace(/^<>/u, "!=");
      else if (inside.startsWith("$")) {
        const [symbol, locale = ""] = inside.slice(1).split("-");
        if (symbol) text(symbol);
        const language = languages[locale.slice(-3).toLowerCase()];
        if (language) section.language = language;
      } else if (/^(h+|m+|s+)$/iu.test(inside)) {
        section.elapsed = true;
        section.tokens.push({ t: "date", v: `[${inside.toLowerCase()}]` });
      }
    } else if (section.date) at = dateToken(section, code, at, text);
    else if (/^general/iu.test(rest)) (section.tokens.push({ t: "general" }), (at += 6));
    else if (letter === "0" || letter === "#" || letter === "?") section.tokens.push({ t: "digit", v: letter });
    else if (letter === "." && !section.tokens.some((token) => token.t === "point")) section.tokens.push({ t: "point" });
    else if (letter === ",") section.tokens.push({ t: "comma" });
    else if (letter === "%") section.tokens.push({ t: "percent" });
    else if (/^[eE][+-]/u.test(rest)) (section.tokens.push({ t: "exp", v: rest[1] }), (at += 1));
    else if (letter === "/" && section.tokens.some((token) => token.t === "digit")) section.tokens.push({ t: "slash" });
    else if (letter === "@") section.tokens.push({ t: "at" });
    else text(letter);
  }
  return section;
}

/** One of a date's or a time's parts read at `at`; answers where it ended. */
function dateToken(section: Section, code: string, at: number, text: (value: string) => void): number {
  const rest = code.slice(at);
  const ampm = /^(AM\/PM|A\/P|오전\/오후|上午\/下午)/iu.exec(rest);
  if (ampm) {
    section.tokens.push({ t: "ampm" });
    return at + ampm[0].length - 1;
  }
  const run = /^([yY]+|[mM]+|[dD]+|[hH]+|[sS]+|[eE]+|[aA]{3,4}|[gG]+|[bB]+)/u.exec(rest);
  if (run) {
    section.tokens.push({ t: "date", v: run[0].toLowerCase() });
    return at + run[0].length - 1;
  }
  const tenths = /^\.(0+)/u.exec(rest);
  const before = section.tokens.filter((token) => token.t === "date").pop();
  if (tenths && before?.t === "date" && /^s/u.test(before.v)) {
    section.tokens.push({ t: "date", v: `.${tenths[1].length}` });
    return at + tenths[0].length - 1;
  }
  text(code[at]);
  return at;
}

const element = (name: string, attributes: Record<string, string | number | boolean | undefined> = {}, inside = ""): string => {
  const written = Object.entries(attributes).filter(([, value]) => value !== undefined && value !== false).map(([key, value]) => ` ${key}="${escaped(String(value))}"`).join("");
  return inside ? `<${name}${written}>${inside}</${name}>` : `<${name}${written}/>`;
};
const words = (value: string) => (value ? `<number:text>${escaped(value)}</number:text>` : "");
/** What a section shows that shows nothing. */
const nothing = "<number:text></number:text>";
/** The last of a list's places that passes, -1 where none does. */
const lastWhere = <T,>(list: T[], passes: (one: T) => boolean): number => {
  for (let at = list.length - 1; at >= 0; at -= 1) if (passes(list[at])) return at;
  return -1;
};

/** A fraction's section: the whole part where a space parts it from the numerator, and the denominator's digits or its fixed number. */
function fractionOf(tokens: Token[], slash: number, head: string, outside: (from: number, to: number) => string): { kind: Kind; inside: string } {
  const above = tokens.slice(0, slash);
  const parting = lastWhere(above, (token) => token.t === "text" && /\s/u.test(token.v));
  const wholeDigits = parting >= 0 ? above.slice(0, parting).filter((token): token is { t: "digit"; v: string } => token.t === "digit") : [];
  const numerator = above.slice(parting + 1).filter((token) => token.t === "digit").length;
  const below = tokens.slice(slash + 1);
  const ends = lastWhere(below, (token) => token.t === "digit" || (token.t === "text" && /^\d+/u.test(token.v)));
  const fixed = below.find((token): token is { t: "text"; v: string } => token.t === "text" && /^\d+/u.test(token.v));
  const denominator = below.filter((token) => token.t === "digit").length;
  return { kind: "float", inside: head + element("number:fraction", {
    "number:min-integer-digits": parting >= 0 ? wholeDigits.filter((token) => token.v === "0").length : undefined,
    "number:min-numerator-digits": Math.max(1, numerator),
    "number:min-denominator-digits": fixed ? undefined : Math.max(1, denominator),
    "number:denominator-value": fixed ? Number.parseInt(fixed.v, 10) : undefined,
    "number:max-denominator-value": fixed ? undefined : 10 ** Math.max(1, denominator) - 1,
  }) + outside(slash + 1 + ends + 1, tokens.length) };
}

/** A section's content as a data style holds it, and what kind of value it shows. */
function contentOf(section: Section): { kind: Kind; inside: string } {
  const { tokens } = section;
  if (section.date) return dateContentOf(section);
  if (tokens.some((token) => token.t === "at")) {
    return { kind: "text", inside: tokens.map((token) => (token.t === "at" ? "<number:text-content/>" : token.t === "text" ? words(token.v) : "")).join("") };
  }
  const digits = tokens.map((token, at) => (token.t === "digit" ? at : -1)).filter((at) => at >= 0);
  if (!digits.length) {
    const general = tokens.some((token) => token.t === "general");
    return { kind: "float", inside: tokens.map((token) => (token.t === "general" ? element("number:number", { "number:min-integer-digits": 1 }) : token.t === "text" ? words(token.v)
      : token.t === "fill" ? `<number:fill-character>${escaped(token.v)}</number:fill-character>` : "")).join("") || (general ? "" : nothing) };
  }
  const firstDigit = digits[0];
  const lastDigit = digits[digits.length - 1];
  const point = tokens.findIndex((token) => token.t === "point");
  const exp = tokens.findIndex((token) => token.t === "exp");
  const slash = tokens.findIndex((token) => token.t === "slash");
  const percent = tokens.some((token) => token.t === "percent");
  const outside = (from: number, to: number) => tokens.slice(from, to).map((token) => (token.t === "text" ? words(token.v) : token.t === "percent" ? words("%")
    : token.t === "fill" ? `<number:fill-character>${escaped(token.v)}</number:fill-character>` : "")).join("");
  const intEnd = [point, exp, slash].filter((at) => at >= 0).reduce((least, at) => Math.min(least, at), lastDigit + 1);
  const integer = tokens.slice(firstDigit, intEnd);
  const integerDigits = integer.filter((token) => token.t === "digit");
  let scaled = 0;
  for (let at = intEnd - 1; at >= firstDigit && tokens[at]?.t === "comma"; at -= 1) scaled += 1;
  if (exp < 0 && slash < 0) for (let at = lastDigit + 1; tokens[at]?.t === "comma"; at += 1) scaled += 1;
  // A comma with a digit after it in the whole part groups thousands; those after the last digit scale by a thousand each.
  const grouping = integer.some((token, at) => token.t === "comma" && integer.slice(at + 1).some((one) => one.t === "digit"));
  const decimals = point >= 0 ? tokens.slice(point + 1, exp >= 0 ? exp : tokens.length).filter((token): token is { t: "digit"; v: string } => token.t === "digit") : [];
  const embedded: string[] = [];
  integer.forEach((token, at) => {
    if (token.t !== "text" || at === 0) return;
    const after = integer.slice(at + 1).filter((one) => one.t === "digit").length;
    embedded.push(element("number:embedded-text", { "number:position": after }, escaped(token.v)));
  });
  const minInteger = integerDigits.filter((token) => token.v === "0").length;
  const head = outside(0, firstDigit);
  if (slash >= 0) return fractionOf(tokens, slash, head, outside);
  if (exp >= 0) {
    const powers = tokens.slice(exp + 1).filter((token) => token.t === "digit").length;
    const lastPower = tokens.map((token, at) => (token.t === "digit" && at > exp ? at : -1)).reduce((most, at) => Math.max(most, at), exp);
    return { kind: percent ? "percentage" : "float", inside: head + element("number:scientific-number", {
      "number:decimal-places": decimals.length, "number:min-decimal-places": decimals.filter((token) => token.v === "0").length, "number:min-integer-digits": minInteger,
      "number:min-exponent-digits": Math.max(1, powers), "number:exponent-interval": integerDigits.length > 1 && integerDigits.some((token) => token.v === "#") ? integerDigits.length : 1,
      "number:forced-exponent-sign": tokens[exp].t === "exp" && tokens[exp].v === "+",
    }) + outside(lastPower + 1, tokens.length) };
  }
  const number = element("number:number", {
    "number:decimal-places": decimals.length, "number:min-decimal-places": decimals.filter((token) => token.v === "0").length, "number:min-integer-digits": minInteger,
    "number:grouping": grouping, "number:display-factor": scaled ? 1000 ** scaled : undefined,
  }, embedded.join(""));
  const afterPoint = point >= 0 ? tokens.slice(point + 1) : [];
  const lastDecimal = lastWhere(afterPoint, (one) => one.t === "digit");
  const middle = afterPoint.filter((token, at) => token.t === "text" && at < lastDecimal).map((token) => (token.t === "text" ? token.v : "")).join("");
  return { kind: percent ? "percentage" : "float", inside: head + number + words(middle) + outside(lastDigit + 1, tokens.length) };
}

/** A date's or a time's section as a data style holds it. */
function dateContentOf(section: Section): { kind: Kind; inside: string } {
  const parts = section.tokens;
  const isHour = (token: Token | undefined) => token?.t === "date" && /^(h|\[h)/u.test(token.v);
  const isSecond = (token: Token | undefined) => token?.t === "date" && /^(s|\[s)/u.test(token.v);
  const dated = parts.filter((token) => token.t === "date" || token.t === "ampm");
  let timeOnly = true;
  const inside = parts.map((token) => {
    if (token.t === "text") return words(token.v);
    if (token.t === "ampm") return "<number:am-pm/>";
    if (token.t === "fill") return "";
    if (token.t !== "date") return "";
    const where = dated.indexOf(token);
    const v = token.v.replace(/^\[|\]$/gu, "");
    const long = v.length > 1 ? "long" : undefined;
    if (/^\.\d$/u.test(token.v)) return "";
    if (v.startsWith("y") || v.startsWith("e") || v.startsWith("b")) return (timeOnly = false, element("number:year", { "number:style": v.length > 2 || v.startsWith("e") ? "long" : undefined }));
    if (v.startsWith("g")) return (timeOnly = false, element("number:era", { "number:style": v.length > 2 ? "long" : undefined }));
    if (v.startsWith("d")) return (timeOnly = false, v.length > 2 ? element("number:day-of-week", { "number:style": v.length > 3 ? "long" : undefined })
      : element("number:day", { "number:style": long }));
    if (v.startsWith("a")) return (timeOnly = false, element("number:day-of-week", { "number:style": v.length > 3 ? "long" : undefined }));
    if (v.startsWith("h")) return element("number:hours", { "number:style": long });
    if (v.startsWith("s")) {
      const next = parts[parts.indexOf(token) + 1];
      const places = next?.t === "date" && /^\.\d$/u.test(next.v) ? Number(next.v.slice(1)) : undefined;
      return element("number:seconds", { "number:style": long, "number:decimal-places": places });
    }
    const minute = token.v.startsWith("[") || isHour(dated[where - 1]) || isSecond(dated[where + 1]);
    if (minute) return element("number:minutes", { "number:style": long });
    timeOnly = false;
    return element("number:month", { "number:style": v.length === 2 || v.length >= 4 ? "long" : undefined, "number:textual": v.length >= 3 || undefined });
  }).join("");
  return { kind: timeOnly ? "time" : "date", inside };
}

const tags: Record<Kind, string> = { float: "number:number-style", percentage: "number:percentage-style", date: "number:date-style", time: "number:time-style", text: "number:text-style" };

/** A data style named `name` for a number format; null for General, which wants none. */
export function dataStyleOf(code: string, name: string): DataStyle | null {
  if (/^\s*general\s*$/iu.test(code) || !code.trim()) return null;
  const sections = sectionsOf(code).slice(0, 4).map(sectionOf);
  // The day's name the Korean way (aaa, aaaa) is the Korean language's.
  for (const section of sections) if (!section.language && section.tokens.some((token) => token.t === "date" && token.v.startsWith("a"))) section.language = ["ko", "KR"];
  const made = sections.map(contentOf);
  const style = (at: number, maps: string, volatile: boolean, own: string): string => {
    const section = sections[at];
    const { kind, inside } = made[at];
    const attributes: Record<string, string | boolean | undefined> = {
      "style:name": own, "style:volatile": volatile || undefined, "number:language": section.language?.[0], "number:country": section.language?.[1],
      "number:truncate-on-overflow": section.elapsed ? "false" : undefined,
    };
    const colour = section.colour === undefined ? "" : element("style:text-properties", { "fo:color": hex(section.colour) });
    return element(tags[kind], attributes, `${colour}${inside || nothing}${maps}`);
  };
  const map = (condition: string, to: string) => element("style:map", { "style:condition": `value()${condition}`, "style:apply-style-name": to });
  const conditioned = sections.some((section) => section.condition);
  if (sections.length === 1) return { kind: made[0].kind, xml: style(0, "", false, name) };
  let rules: [number, string][];
  if (conditioned) rules = sections.slice(0, -1).map((section, at) => [at, section.condition ?? (at === 0 ? ">0" : "<0")]);
  else if (sections.length === 2) rules = [[0, ">=0"]];
  else if (sections.length === 3) rules = [[0, ">0"], [1, "<0"]];
  else rules = [[0, ">0"], [1, "<0"], [2, "=0"]];
  const main = conditioned || sections.length < 4 ? sections.length - 1 : 3;
  const xml = rules.map(([at], n) => style(at, "", true, `${name}P${n}`)).join("") + style(main, rules.map(([, condition], n) => map(condition, `${name}P${n}`)).join(""), false, name);
  return { kind: made[0].kind === "text" ? made[main].kind : made[0].kind, xml };
}
