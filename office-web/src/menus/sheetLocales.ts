// The locales File › Settings offers a workbook: a country, and its language in brackets where the country has more
// than one in the list ("캐나다 (프랑스어)", "Spain (Catalan)"), in the screens' language and in its order. A
// workbook's locale that isn't among them is offered too. One the engine doesn't read yet is left out (workbookRegions.ts).
import { readInRegion } from "@leafen/shared-web/workbookRegions";
import type { Choice } from "./types";

// The locales, by their tags; one after a star is named with its language.
const LIST = "el-GR nl-NL *nn-NO *nb-NO zh-TW ko-KR da-DK de-DE lv-LV ru-RU ro-RO lt-LT es-MX mn-MN en-US my-MM es-VE vi-VN be-BY es-BO "
  + "mk-MK bg-BG pt-BR sr-RS sv-SE de-CH es-ES *ca-ES sk-SK sl-SI hy-AM es-AR en-IE az-AZ sq-AL es-EC en-GB *cy-GB en-AU es-UY uz-UZ "
  + "uk-UA he-IL ar-EG it-IT hi-IN *gu-IN *mr-IN *ml-IN *bn-IN *as-IN *or-IN *kn-IN *ta-IN *te-IN *pa-IN id-ID ja-JP ka-GE zh-CN "
  + "cs-CZ es-CL kk-KZ *en-CA *fr-CA es-CO hr-HR th-TH tr-TR es-PY pt-PT pl-PL fr-FR fi-FI fil-PH hu-HU zh-HK";

/** The tags of all of them, whether the engine reads them yet or not. */
export const everyLocale = (): string[] => LIST.split(" ").map((item) => item.replace("*", ""));

/** The locales to choose a workbook's from, `now` among them, named in the screens' language (`screens`) and in its order. */
export function localeChoices(now: string, screens: string): Choice[] {
  const regions = new Intl.DisplayNames([screens, "en"], { type: "region" });
  // Hong Kong and Macao, without "SAR China".
  const short = new Intl.DisplayNames([screens, "en"], { type: "region", style: "short" });
  const languages = new Intl.DisplayNames([screens, "en"], { type: "language" });
  const listed = LIST.split(" ").map((item) => ({ tag: item.replace("*", ""), language: item.startsWith("*") }))
    .filter(({ tag }) => readInRegion(new Intl.Locale(tag)));
  if (now && !listed.some(({ tag }) => tag === now)) listed.push({ tag: now, language: true });
  const named = (tag: string, language: boolean) => {
    const locale = new Intl.Locale(tag);
    const region = (["HK", "MO"].includes(locale.region ?? "") ? short : regions).of(locale.region ?? "") ?? tag;
    return language ? `${region} (${languages.of(locale.language) ?? locale.language})` : region;
  };
  const order = new Intl.Collator([screens, "en"]);
  return listed.map(({ tag, language }) => ({ value: tag, label: named(tag, language) })).sort((one, other) => order.compare(one.label, other.label));
}
