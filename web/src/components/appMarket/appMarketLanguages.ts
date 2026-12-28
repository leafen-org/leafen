import type { AppCatalogEntry } from "@/appPlatformWire.generated";

/**
 * Which apps the market lists by the languages they speak. As it opens it
 * lists the apps that speak the person's screen language; where one list — the
 * shelf as it opens, a category, a search — has fewer than five of those, the
 * apps that speak English come into it as well, and they come into every list
 * once the person keeps "영어 앱도 보기" on. An app that is drawn in English
 * because it doesn't speak the screen language says so beside its name
 * ("영어로 표시"). An app installed here, and Leafen's own — which every
 * language of Leafen's screens names (lib/leafenAppWords.ts) — are listed
 * whatever languages they say. An app that speaks neither the screen language
 * nor English is listed only installed. On a screen in English the apps in
 * English are the person's own, and there is nothing more to show.
 */

/** Below this many apps in the person's language, a list takes the apps in English as well. */
export const FEWEST_IN_OWN_LANGUAGE = 5;

/**
 * The language a tag counts as, for whether an app speaks the screen's: its
 * base language ("pt-BR" and "pt" alike), Chinese by its script ("zh-TW" is
 * "zh-Hant", "zh" alone "zh-Hans", as the likely script of each).
 */
export function languageKey(tag: string): string {
  try {
    const locale = new Intl.Locale(tag);
    return locale.language === "zh" ? `zh-${locale.maximize().script ?? "Hans"}` : locale.language;
  } catch {
    return tag.toLowerCase().split(/[-_]/u)[0] ?? "";
  }
}

/**
 * The languages an app's entry says it speaks. An entry that names none says
 * them by the languages its name is given in — `leafen app publish` fills the
 * list with those and its screen's words' —, and one with no name in any
 * language reads as English. An app no catalog lists says them itself, by its
 * package, or none: what its screen is in isn't known then, and nothing is
 * said of it.
 */
export function entryLanguages(entry: Pick<AppCatalogEntry, "languages" | "name" | "catalogId">): string[] {
  if (!entry.catalogId) return entry.languages;
  const said = entry.languages?.length ? entry.languages : Object.keys(entry.name ?? {});
  return said.length ? said : ["en"];
}

/** Leafen's own apps: the built-in ones, and those Leafen's own catalog lists as made by Leafen. */
export function leafensOwn(entry: Pick<AppCatalogEntry, "catalogKind" | "developer">) {
  return entry.catalogKind === "builtin" || (entry.catalogKind === "official" && entry.developer === "Leafen");
}

/** What the market knows of an app for its languages. */
export type LanguageFacts = { languages: readonly string[]; leafens: boolean; installed: boolean };

const speaks = (app: LanguageFacts, key: string) => app.languages.some((tag) => languageKey(tag) === key);

/** Whether an app is drawn in English on a screen in `screen`: it doesn't speak that language and does English, and isn't Leafen's. */
export function drawnInEnglish(app: LanguageFacts, screen: string) {
  const key = languageKey(screen);
  return key !== "en" && !app.leafens && !speaks(app, key) && speaks(app, "en");
}

// Whether an app is listed on a screen in the language `key` with no apps in English brought in.
const listedAnyway = (app: LanguageFacts, key: string) => app.installed || app.leafens || speaks(app, key);

/** Whether an app may be in a list on a screen in `screen` at all: in the person's language, listed anyway, or in English. */
export function mayBeListed(app: LanguageFacts, screen: string) {
  return listedAnyway(app, languageKey(screen)) || speaks(app, "en");
}

/**
 * The apps of one list the market shows on a screen in `screen`, in their
 * order: those in the person's language — and those listed whatever their
 * languages —, with the apps in English too where those are fewer than five
 * or `englishShown` is on.
 */
export function inLanguage<T extends LanguageFacts>(apps: readonly T[], screen: string, englishShown: boolean): T[] {
  const key = languageKey(screen);
  const own = apps.filter((app) => listedAnyway(app, key));
  if (key === "en" || (!englishShown && own.length >= FEWEST_IN_OWN_LANGUAGE)) return own;
  return apps.filter((app) => mayBeListed(app, screen));
}

/** Whether any of the apps is one "영어 앱도 보기" can bring into a list on this screen: the choice is offered only then. */
export function someOnlyInEnglish(apps: readonly LanguageFacts[], screen: string) {
  return apps.some((app) => !app.installed && drawnInEnglish(app, screen));
}
