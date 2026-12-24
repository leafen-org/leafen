// The locale a workbook has from the start: that of the person who makes it, or
// puts it in from their device. An Excel file has no place for one, so the drive
// keeps it beside the file (office-web sheetFileLocale.ts), and a workbook has it
// with it as it comes, from the drive's New menu as from the office's: one given
// it only once its editor is open would have changed since it was made, and a
// file left as it was made goes again (office-web untouchedNew.ts). It is given
// here alone, where a person's own page puts the file in. One that comes another
// way — through the API, a synced folder, an agent — has none, and neither has
// one from before workbooks had any: whose words its numbers and days are in
// isn't known, and none is guessed. Nor has one of a locale the spreadsheet's
// engine doesn't read (workbookRegions.ts). A person gives it one in File ›
// Settings.
import { readInRegion } from "./workbookRegions";

/** The drive's property of a file a workbook's locale is kept in beside it. */
export const LOCALE_PROPERTY = "leafenLocale";

export const localeOf = (tag: string): Intl.Locale | null => {
  try {
    return new Intl.Locale(tag);
  } catch {
    return null;
  }
};

/**
 * The locale a workbook takes for a person who speaks `language`: in the region their browser names it in, else its own.
 * With no script it wasn't named with: the browser reads "en-Latn-AU" as English of no region, the United States'.
 */
export function sheetLocale(language: string): Intl.Locale {
  const spoken = localeOf(language) ?? new Intl.Locale("en");
  const named = (typeof navigator === "undefined" ? [] : navigator.languages ?? []).map(localeOf)
    .find((one) => one?.language === spoken.language && one.region);
  return new Intl.Locale(spoken.baseName, { region: named?.region ?? spoken.region ?? spoken.maximize().region });
}

/** A locale as a format's locale is named: its language and region, with a script only where the region's isn't the one it has ("zh-TW", "sr-Latn-RS"). */
export function localeTag(locale: Intl.Locale): string {
  const plain = localeOf(`${locale.language}${locale.region ? `-${locale.region}` : ""}`);
  return plain && plain.maximize().script === locale.maximize().script ? plain.toString() : locale.toString();
}

const EXCEL = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet";

/** Whether a file from a person's device is a workbook, by its type, or its name where the device knows no type for it. */
export const isWorkbook = ({ type, name }: { type: string; name: string }): boolean => type === EXCEL || (!type && /\.xlsx$/iu.test(name));

/** What the drive keeps beside a file of this type from the start, made or put in on a page in the language its screens speak: a workbook's locale, where the engine reads it. */
export function madeWith(mimeType: string): Record<string, string> | undefined {
  if (mimeType !== EXCEL) return undefined;
  const locale = sheetLocale(document.documentElement.lang || "en");
  return readInRegion(locale) ? { [LOCALE_PROPERTY]: localeTag(locale) } : undefined;
}

/** The same of a file a person puts in from their device; not of a copy of a file of the drive, which has what that file has. */
export const putInWith = (file: { type: string; name: string }): Record<string, string> | undefined => (isWorkbook(file) ? madeWith(EXCEL) : undefined);
