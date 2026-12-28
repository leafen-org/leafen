// The regions the spreadsheet's engine reads and writes numbers, dates and
// times in, by their tags: the one list of them in the screens, which its
// build is held against (leafen-office/office-editor/build-craft.mjs), so that
// one it learns or loses is one here too. A workbook is given no locale the
// engine would read as another: what is typed in one it doesn't know would go
// in as something else with nothing said — 1.5 as the first of May where the
// language's other regions write a comma — or stay words. Such a workbook has
// none, and is read as one from before workbooks had any.

export const WORKBOOK_REGIONS: readonly string[] = [
  "en-US", "en-GB", "en-IN", "en-CH", "es-ES", "de-DE", "de-CH", "fr-FR", "fr-CH", "it-IT", "it-CH", "nl-NL", "pt-BR", "pt-PT",
  "ru-RU", "cs-CZ", "ja-JP", "ko-KR", "zh-CN", "zh-TW",
  "af-ZA", "am-ET", "ar-EG", "as-IN", "az-AZ", "be-BY", "bg-BG", "bn-BD", "bn-IN", "ca-ES", "cy-GB", "da-DK", "el-GR", "en-AU", "en-CA", "en-IE",
  "es-AR", "es-BO", "es-CL", "es-CO", "es-EC", "es-MX", "es-PY", "es-UY", "es-VE", "fa-IR", "fi-FI", "fil-PH", "fr-CA", "gu-IN", "ha-NG", "he-IL",
  "hi-IN", "hr-HR", "hu-HU", "hy-AM", "id-ID", "ka-GE", "kk-KZ", "km-KH", "kn-IN", "lt-LT", "lv-LV", "mk-MK", "ml-IN", "mn-MN", "mr-IN", "ms-MY",
  "my-MM", "nb-NO", "ne-NP", "nn-NO", "or-IN", "pa-IN", "pl-PL", "ro-RO", "si-LK", "sk-SK", "sl-SI", "sq-AL", "sr-RS", "sv-SE", "sw-TZ", "ta-IN",
  "te-IN", "th-TH", "tr-TR", "uk-UA", "ur-PK", "uz-UZ", "vi-VN", "zh-HK",
];

const named = (locale: Intl.Locale) => `${locale.language}-${locale.maximize().region}`;

/** What a locale parts a fraction and thousands with, and the order it writes a day, a month and a year in. */
function marks(tag: string): string {
  const number = new Intl.NumberFormat(tag, { numberingSystem: "latn" }).formatToParts(1234567.8);
  const mark = (type: string) => (number.find((part) => part.type === type)?.value ?? "").replace(/\s/u, " ").replace("’", "'");
  const day = new Intl.DateTimeFormat(tag, { dateStyle: "short", calendar: "gregory", numberingSystem: "latn", timeZone: "UTC" });
  const order = day.formatToParts(0).map(({ type }) => type[0]).filter((type) => "ymd".includes(type)).join("");
  return [mark("decimal"), mark("group"), order].join("|");
}

/**
 * Whether the engine reads a workbook of this locale as people there write: it has the region, or one of the same
 * language and letters that writes a number and a day alike (Belgium's French as France's, not Mexico's Spanish as Spain's).
 */
export function readInRegion(locale: Intl.Locale): boolean {
  const own = named(locale);
  if (WORKBOOK_REGIONS.includes(own)) return true;
  const { script } = locale.maximize();
  return WORKBOOK_REGIONS.some((tag) => {
    const region = new Intl.Locale(tag);
    return region.language === locale.language && region.maximize().script === script && marks(tag) === marks(own);
  });
}
