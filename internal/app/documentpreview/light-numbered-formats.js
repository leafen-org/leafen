// The number formats a workbook may name by their number alone that aren't alike everywhere: which day, hour or amount
// each is shown as, the spreadsheet that opens the file goes by its own language. A Korean, Japanese or Chinese Excel
// writes its dates so (27 to 36, 50 to 58) and a Thai one its numbers too (59 to 81), with nothing in the file saying what
// they are; any other shows them as its own nearest. The light view (light-number-words.js), a published workbook's
// values, two versions compared and the Office Editor's engines, which know none of them, all take them from here.
// A year is written by the common calendar: the Japanese era's and Taiwan's own years no engine here can write.

/** A locale to ask the browser about: the United States' for one it holds nothing of. */
export function askable(locale) {
  try {
    return Intl.DateTimeFormat.supportedLocalesOf(locale).length ? locale : "en-US";
  } catch {
    return "en-US";
  }
}

/**
 * The short date a locale writes a day in, where the page doesn't say it: in figures in its order, the year whole, a
 * day or month in two where it writes one so, without the full stop a Korean date ends with ("dd.mm.yyyy", "yyyy. m. d").
 */
export function shortDateOf(locale) {
  let parts = [];
  try {
    parts = new Intl.DateTimeFormat(askable(locale), { dateStyle: "short", timeZone: "UTC", calendar: "gregory", numberingSystem: "latn" }).formatToParts(Date.UTC(2008, 0, 5));
  } catch {
    return "m/d/yyyy";
  }
  const codes = parts.map(({ type, value }) => ({ year: "yyyy", month: value.length > 1 ? "mm" : "m", day: value.length > 1 ? "dd" : "d" })[type] ?? (type === "literal" ? value : ""));
  while (codes.length && !/[ymd]/u.test(codes[codes.length - 1])) codes.pop();
  return codes.join("") || "m/d/yyyy";
}

// The region's own short date, by itself and before the time.
const DAY = "day", MOMENT = "moment";
/** Amounts in dollars, a sign for each: 23 to 26 where the letters are Chinese, Japanese or Korean, 63 to 66 anywhere. */
const amounts = (first, sign) => ["#,##0", "#,##0.00"].flatMap((number, at) => ["", "[Red]"].map((colour, red) =>
  [`${sign}${number}_);${colour}\\(${sign}${number}\\)`, first + 2 * at + red]));
const thai = [
  ["0", 59], ["0.00", 60], ["#,##0", 61], ["#,##0.00", 62], ...amounts(63, '"฿"'), ["0%", 67], ["0.00%", 68], ["# ?/?", 69], ["# ??/??", 70],
  [DAY, 71, 72], ["d-mmm-yy", 73], ["d-mmm", 74], ["mmm-yy", 75], ["h:mm", 76], ["h:mm:ss", 77], [MOMENT, 78], ["mm:ss", 79], ["[h]:mm:ss", 80], ["mm:ss.0", 81],
];
const byNumber = (...lines) => new Map([...lines, ...thai].flatMap(([code, ...ids]) => ids.map((id) => [id, code])));

const written = {
  ko: byNumber(['yyyy"年" mm"月" dd"日"', 27, 36, 50, 57], ["mm-dd", 28, 29, 51, 54, 58], ["mm-dd-yy", 30], ['yyyy"년" mm"월" dd"일"', 31],
    ['h"시" mm"분"', 32], ['h"시" mm"분" ss"초"', 33], ["yyyy-mm-dd", 34, 35, 52, 53, 55, 56], ...amounts(23, "\\$")),
  ja: byNumber(["yyyy.m.d", 27, 36, 50, 57], ['yyyy"年"m"月"d"日"', 28, 29, 31, 51, 54, 58], ["m/d/yy", 30], ['h"時"mm"分"', 32],
    ['h"時"mm"分"ss"秒"', 33], ['yyyy"年"m"月"', 34, 52, 55], ['m"月"d"日"', 35, 53, 56], ...amounts(23, "\\$")),
  hans: byNumber(['yyyy"年"m"月"', 27, 36, 50, 52, 57], ['m"月"d"日"', 28, 29, 51, 53, 54, 58], ["m-d-yy", 30], ['yyyy"年"m"月"d"日"', 31],
    ['h"时"mm"分"', 32], ['h"时"mm"分"ss"秒"', 33], ['AM/PMh"时"mm"分"', 34, 55], ['AM/PMh"时"mm"分"ss"秒"', 35, 56], ...amounts(23, "\\$")),
  hant: byNumber(["yyyy/m/d", 27, 36, 50, 57], ['yyyy"年"m"月"d"日"', 28, 29, 31, 51, 54, 58], ["m/d/yy", 30], ['hh"時"mm"分"', 32],
    ['hh"時"mm"分"ss"秒"', 33], ['AM/PMhh"時"mm"分"', 34, 52, 55], ['AM/PMhh"時"mm"分"ss"秒"', 35, 53, 56], ...amounts(23, '"US$"')),
  other: byNumber(["General", 23, 24, 25, 26], [DAY, 27, 28, 29, 30, 31, 36, 50, 51, 52, 53, 54, 55, 56, 57, 58], ["h:mm:ss", 32, 33, 34, 35]),
};

/** Which of them a locale's spreadsheet goes by. */
function kindOf(locale) {
  const [language, ...rest] = String(locale ?? "").toLowerCase().split(/[-_]/u);
  if (language === "zh") return rest.some((part) => ["hant", "tw", "hk", "mo"].includes(part)) ? "hant" : "hans";
  return language === "ko" || language === "ja" ? language : "other";
}

/** Whether a number is one of these, whose format is the region's to say where the file says none for it. */
export const isNumbered = (id) => written.other.has(id);

/**
 * The format number `id` is shown in, in a region (`locale`, and the short `date` it writes a day in where the page says
 * it); undefined for a number that isn't one of these.
 */
export function numberedFormat(id, { locale, date } = {}) {
  const code = written[kindOf(locale)].get(id);
  if (code !== DAY && code !== MOMENT) return code;
  const day = date || shortDateOf(locale);
  return code === DAY ? day : `${day} h:mm`;
}

/** Whether `code` is what some region shows number `id` in. */
export const isFormatOf = (id, code) => Object.values(written).some((formats) => {
  const said = formats.get(id);
  // A region's own day is in figures, with what stands between them.
  return said === code || ((said === DAY || said === MOMENT) && /^(?=.*y)(?=.*m)(?=.*d)(?:[ymd]|[^\p{L}0#?]|"[^"]*"|\\.)+(?: h:mm)?$/u.test(code));
});
