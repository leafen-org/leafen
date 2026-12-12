import { i18next } from "@/i18n";
import type { GraphProperty } from "@/contentGraph";
import { NUMBER_FORMATS, numberFormatCode, numberFormatForProperty, type NumberFormat } from "@/components/database/numberFormat";

/**
 * The currency of the region each screen language most likely means, by its
 * code: the one the server gives a template of Leafen's own made in that
 * language (database_starter_own_defaults.go, which reads it from the
 * language's likely region), so the customizer's preview shows the amounts
 * the made database will.
 */
const LANGUAGE_CURRENCIES: Readonly<Record<string, string>> = {
  af: "ZAR", am: "ETB", ar: "EGP", az: "AZN", bg: "BGN", bn: "BDT", cs: "CZK", da: "DKK", de: "EUR", el: "EUR",
  en: "USD", es: "EUR", fa: "IRR", fi: "EUR", fil: "PHP", fr: "EUR", gu: "INR", ha: "NGN", he: "ILS", hi: "INR",
  hr: "HRK", hu: "HUF", id: "IDR", it: "EUR", ja: "JPY", kk: "KZT", km: "KHR", kn: "INR", ko: "KRW", ml: "INR",
  mr: "INR", ms: "MYR", my: "MMK", nb: "NOK", ne: "NPR", nl: "EUR", pa: "INR", pl: "PLN", "pt-BR": "BRL",
  "pt-PT": "EUR", ro: "RON", ru: "RUB", si: "LKR", sk: "EUR", sl: "EUR", sr: "RSD", sv: "SEK", sw: "TZS", ta: "INR",
  te: "INR", th: "THB", tr: "TRY", uk: "UAH", ur: "PKR", uz: "UZS", vi: "VND", "zh-Hans": "CNY", "zh-Hant": "TWD",
};

/** The number format of the screen language's region currency, none where Leafen's formats lack it. */
function regionCurrencyFormat(language: string): NumberFormat | undefined {
  const code = LANGUAGE_CURRENCIES[language] ?? LANGUAGE_CURRENCIES[language.split("-")[0]];
  return code ? NUMBER_FORMATS.find((format) => numberFormatCode(format) === code) : undefined;
}

/**
 * A template of Leafen's own's properties as the server makes them in the
 * screen's language: each number in a currency in the region's currency
 * (the CRM's estimated value in won on a Korean screen, in dollars on an
 * English one); a template matching a starter keeps its own.
 */
export function inRegionCurrency(properties: GraphProperty[], own: boolean | undefined, language = i18next.resolvedLanguage ?? "en"): GraphProperty[] {
  const format = own ? regionCurrencyFormat(language) : undefined;
  if (!format) return properties;
  return properties.map((property) => property.type === "number" && numberFormatCode(numberFormatForProperty(property))
    && numberFormatForProperty(property) !== format ? { ...property, config: { ...property.config, numberFormat: format } } : property);
}
