import type { ParsedResult, ParsingOption, ParsingReference } from "chrono-node";
import { mentionDateLanguage } from "./mentionDateWords";

/**
 * A typed date its screen language's words leave unread
 * (mentionDateGrammar.ts) read by that language's own date parser, where
 * there is one: Japanese, Chinese, French, German, Spanish, Portuguese and
 * Dutch ("15 de diciembre", "übermorgen", "下周一", "el viernes"). The
 * first date the words hold is the one, counted forward from now, back
 * where the language's word for "ago" is among them ("vor 3 Tagen"). The
 * parser loads with the reader (MentionMenu), in the screen's language.
 */
type LanguageParse = (text: string, reference?: ParsingReference, option?: ParsingOption) => ParsedResult[];

const PARSERS: Readonly<Record<string, () => Promise<{ parse: LanguageParse }>>> = {
  ja: () => import("chrono-node/ja"),
  "zh-Hans": () => import("chrono-node/zh"),
  "zh-Hant": () => import("chrono-node/zh"),
  fr: () => import("chrono-node/fr"),
  de: () => import("chrono-node/de"),
  es: () => import("chrono-node/es"),
  "pt-BR": () => import("chrono-node/pt"),
  nl: () => import("chrono-node/nl"),
};

// Each language's word that turns the date read back from now.
const AGO: Readonly<Record<string, readonly string[]>> = {
  ja: ["前"], "zh-Hans": ["之前"], "zh-Hant": ["過去"], fr: ["il y a"], de: ["vor"], es: ["hace", "atrás"], "pt-BR": ["atrás"],
  nl: ["geleden"],
};

let loaded: { language: string; parse: LanguageParse } | null = null;

/** Loads the screen language's date parser, if it has one; resolves once it is there (or failed to come). */
export async function loadMentionDateLanguage(language = mentionDateLanguage()): Promise<void> {
  const load = PARSERS[language];
  if (!load || loaded?.language === language) return;
  try {
    const { parse } = await load();
    loaded = { language, parse };
  } catch {
    // Without it the words and English's reader read what they can.
  }
}

/** The first date the screen language's parser reads in `text`, or null. */
export function readWithLanguageParser(text: string, reference: { instant: Date; timezone: number }, language: string) {
  if (loaded?.language !== language) return null;
  const lower = text.toLowerCase();
  const back = (AGO[language] ?? []).some((word) => lower.includes(word));
  const [found] = loaded.parse(text, reference, { forwardDate: !back });
  if (!found) return null;
  const { start } = found;
  const year = start.get("year") ?? 0;
  if (year < 100 || year > 9999) return null;
  const pad = (value: number | null) => String(value ?? 0).padStart(2, "0");
  const day = `${year}-${pad(start.get("month"))}-${pad(start.get("day"))}`;
  const withTime = start.isCertain("hour") || start.isCertain("minute");
  const relative = [...start.tags()].some((tag) => tag === "result/relativeDate");
  return { date: withTime ? `${day}T${pad(start.get("hour"))}:${pad(start.get("minute"))}` : day, withTime,
    named: !/\d/u.test(found.text), ...relative ? { relative } : {} };
}
