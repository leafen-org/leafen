// The languages every app on the server speaks, and which one a person reads:
// what a browser asks for, mapped onto them, and the language an account
// chose, kept in this browser per account for the next load. Each app loads
// its own words for it (the documents' web/src/i18n/index.ts).
//
// Display metadata for every language with a catalog. `value` matches the
// folder/wrapper name and `label` is the endonym shown to the user; the codes
// are the account-state allow-list's (contracts/auth-wire.json).
//
// Which of them can be chosen is decided there, in one place. None is hidden
// now: all 58 are offered in every language list (the first run's, the
// account's and Settings'). A language marked "hidden" on its line there
// would stay here and in an app's catalogs, but no list would offer it, browser
// detection would pass over it, the server would refuse it, and an account
// that chose it before would be shown English; dropping the mark and running
// `node scripts/generate-auth-wire.mjs` offers it again.
import { languageVarieties, selectableAccountLanguagePreferences } from "./authWire.generated";
import { inPhoneApp } from "./packagedOrigins";

export interface LanguageOption {
  value: string;
  label: string;
}

const CATALOG_LANGUAGE_OPTIONS: LanguageOption[] = [
  { value: "ko", label: "한국어" },
  { value: "en", label: "English" },
  { value: "ja", label: "日本語" },
  { value: "zh-Hans", label: "简体中文" },
  { value: "zh-Hant", label: "繁體中文" },
  { value: "es", label: "Español" },
  { value: "fr", label: "Français" },
  { value: "de", label: "Deutsch" },
  { value: "pt-BR", label: "Português (Brasil)" },
  { value: "pt-PT", label: "Português (Portugal)" },
  { value: "it", label: "Italiano" },
  { value: "nl", label: "Nederlands" },
  { value: "sv", label: "Svenska" },
  { value: "da", label: "Dansk" },
  { value: "nb", label: "Norsk" },
  { value: "fi", label: "Suomi" },
  { value: "pl", label: "Polski" },
  { value: "cs", label: "Čeština" },
  { value: "sk", label: "Slovenčina" },
  { value: "hu", label: "Magyar" },
  { value: "ro", label: "Română" },
  { value: "el", label: "Ελληνικά" },
  { value: "hr", label: "Hrvatski" },
  { value: "sr", label: "Српски" },
  { value: "sl", label: "Slovenščina" },
  { value: "bg", label: "Български" },
  { value: "uk", label: "Українська" },
  { value: "ru", label: "Русский" },
  { value: "ar", label: "العربية" },
  { value: "he", label: "עברית" },
  { value: "fa", label: "فارسی" },
  { value: "ur", label: "اردو" },
  { value: "hi", label: "हिन्दी" },
  { value: "bn", label: "বাংলা" },
  { value: "ta", label: "தமிழ்" },
  { value: "te", label: "తెలుగు" },
  { value: "mr", label: "मराठी" },
  { value: "gu", label: "ગુજરાતી" },
  { value: "kn", label: "ಕನ್ನಡ" },
  { value: "pa", label: "ਪੰਜਾਬੀ" },
  { value: "ml", label: "മലയാളം" },
  { value: "ne", label: "नेपाली" },
  { value: "si", label: "සිංහල" },
  { value: "vi", label: "Tiếng Việt" },
  { value: "th", label: "ไทย" },
  { value: "id", label: "Bahasa Indonesia" },
  { value: "ms", label: "Bahasa Melayu" },
  { value: "fil", label: "Filipino" },
  { value: "my", label: "မြန်မာ" },
  { value: "km", label: "ខ្មែរ" },
  { value: "tr", label: "Türkçe" },
  { value: "az", label: "Azərbaycanca" },
  { value: "kk", label: "Қазақша" },
  { value: "uz", label: "Oʻzbekcha" },
  { value: "sw", label: "Kiswahili" },
  { value: "am", label: "አማርኛ" },
  { value: "af", label: "Afrikaans" },
  { value: "ha", label: "Hausa" },
];

const selectable = new Set<string>(selectableAccountLanguagePreferences);

/** The languages a person can choose, in this list's order. */
export const LANGUAGE_OPTIONS: LanguageOption[] = CATALOG_LANGUAGE_OPTIONS.filter(({ value }) => selectable.has(value));

/** Languages with a catalog that is hidden until it is translated: none now. */
export const HIDDEN_LANGUAGES: readonly string[] = CATALOG_LANGUAGE_OPTIONS
  .filter(({ value }) => !selectable.has(value))
  .map(({ value }) => value);

/**
 * The languages as the language list names them: each in its own words over
 * its name in the screen's language, in that name's order, so a person finds
 * their own language whatever the screen is in.
 */
export function languageChoices(screenLanguage: string): (LanguageOption & { name: string })[] {
  let names: Intl.DisplayNames | null = null;
  try { names = new Intl.DisplayNames([screenLanguage], { type: "language" }); } catch { names = null; }
  const collator = new Intl.Collator(screenLanguage);
  return LANGUAGE_OPTIONS
    .map((option) => ({ ...option, name: names?.of(option.value) ?? option.label }))
    .sort((a, b) => collator.compare(a.name, b.name));
}

export const SUPPORTED_LANGUAGES = LANGUAGE_OPTIONS.map((option) => option.value);

// Prefix for account-scoped language caches. Never read the old unscoped key as
// a preference: doing so would leak one account's UI language into another
// account or into a public share opened in the same browser.
const LANGUAGE_STORAGE_KEY = "leafen:language";

export function languageStorageKey(userId: string): string {
  return `${LANGUAGE_STORAGE_KEY}:${encodeURIComponent(userId.trim())}`;
}

export function canonicalLanguageTag(language: string): string {
  const normalized = language.trim().replaceAll("_", "-");
  if (!normalized) return "";
  try {
    return Intl.getCanonicalLocales(normalized)[0] ?? normalized;
  } catch {
    return normalized;
  }
}

// Leafen's languages and the varieties of them, by their tags in lower case.
const spoken = new Map<string, string>(
  [...CATALOG_LANGUAGE_OPTIONS.map(({ value }) => [value, value]), ...Object.entries(languageVarieties)].map(([tag, value]) => [tag.toLowerCase(), value]),
);

// The language of Leafen's a tag names: its own (ko-KR is ko), or the one it
// is a variety of (nn is nb, pt-AO pt-PT, zh-TW zh-Hant), and none for one
// Leafen doesn't speak, however close another of Leafen's is. The server reads
// a tag by the same rule from the same list (internal/appwords/spoken.go,
// contracts/auth-wire.json languageVarieties), so what it writes a person, and
// what it tells an app of them, is in the language of the screen before them.
function languageOfTag(tag: string): string | undefined {
  for (let part = canonicalLanguageTag(tag).toLowerCase(); part; part = part.slice(0, Math.max(part.lastIndexOf("-"), 0))) {
    const known = spoken.get(part);
    if (known) return selectable.has(known) ? known : undefined;
  }
  return undefined;
}

/** The first of the languages asked for that Leafen speaks, else English. */
export function resolveSupportedLanguage(requested: readonly string[]): string {
  for (const candidate of requested) {
    const resolved = languageOfTag(candidate);
    if (resolved) return resolved;
  }
  return "en";
}

const hiddenLanguagesLower = new Set(HIDDEN_LANGUAGES.map((language) => language.toLowerCase()));

// A language hidden until it is translated (above; none is now)
// that an account chose before reads in English, the language its catalog
// falls back to; the account keeps it, and it returns once the language is
// offered again.
function hiddenLanguage(pref: string): boolean {
  const lower = canonicalLanguageTag(pref).toLowerCase();
  return hiddenLanguagesLower.has(lower) || hiddenLanguagesLower.has(lower.split("-")[0]);
}

export function normalizeLanguagePreference(pref: string): string | undefined {
  if (pref === "system") return "system";
  return languageOfTag(pref) ?? (hiddenLanguage(pref) ? "en" : undefined);
}

/** Whether a language preference is one a person can choose now: "system" or an offered language. */
export function isSelectableLanguagePreference(pref: string | null | undefined): boolean {
  return pref === "system" || (typeof pref === "string" && SUPPORTED_LANGUAGES.includes(pref));
}

/** The language an account here chose, as this browser keeps it for the next load: "system", a language, or undefined for none. */
export function storedLanguagePreference(userId = ""): string | undefined {
  if (!userId) return undefined;
  try {
    const stored = localStorage.getItem(languageStorageKey(userId));
    if (!stored) return undefined;
    return normalizeLanguagePreference(stored);
  } catch {
    return undefined;
  }
}

/**
 * This device's language: the first the browser asks for that Leafen speaks,
 * else English. The page's own <html lang> is no request of the person's —
 * it names the language the page starts in — so a browser asking only for
 * languages Leafen lacks reads English (Catalan alone read Korean, the
 * language the page was written with, 2026-12-07).
 */
export function browserLanguage(): string {
  return resolveSupportedLanguage(languagesAsked());
}

/** The same language as the browser itself names it, its region with it (ko-KR, zh-TW); the browser's first where Leafen speaks none of them. */
export function browserLanguageTag(): string {
  const asked = languagesAsked();
  return asked.find((tag) => languageOfTag(tag)) ?? asked[0] ?? "en";
}

function languagesAsked(): string[] {
  if (typeof navigator === "undefined") return [];
  return [...(Array.isArray(navigator.languages) ? navigator.languages : []), ...(navigator.language ? [navigator.language] : [])];
}

const RTL_LANGUAGE_BASES = new Set(["ar", "dv", "fa", "he", "ku", "ps", "ur", "yi"]);

export function documentDirectionForLanguage(language: string): "ltr" | "rtl" {
  const base = canonicalLanguageTag(language).toLowerCase().split("-")[0];
  return RTL_LANGUAGE_BASES.has(base) ? "rtl" : "ltr";
}

// ── Language preference API (for the in-app language selector) ─────────────
// "system" = follow the browser; otherwise a released language code. System is
// stored explicitly after a user chooses it so it remains distinguishable from
// an account that has never completed language onboarding.
export function currentLanguagePreference(userId = ""): string {
  return storedLanguagePreference(userId) ?? "system";
}

export function hasCachedLanguagePreference(userId = ""): boolean {
  return storedLanguagePreference(userId) !== undefined;
}

/**
 * The language a page reads in for a language preference: the one it names,
 * the device's for "system" — and the device's always in the phone app, whose
 * person sets it there, for all their apps or for this one in the system's
 * settings, not in Leafen. Every app's page and every part the shared layer
 * draws over one asks here, so a card never speaks another language than the
 * screen under it.
 */
export function resolvedLanguageForPreference(pref: string): string {
  if (inPhoneApp()) return browserLanguage();
  const resolved = normalizeLanguagePreference(pref);
  return resolved && resolved !== "system" ? resolved : browserLanguage();
}

export function cacheLanguagePreference(userId: string, pref: string): boolean {
  const resolved = normalizeLanguagePreference(pref);
  if (!userId || !resolved) return false;
  try {
    localStorage.setItem(languageStorageKey(userId), resolved);
  } catch {
    return false;
  }
  for (const heard of [...hearsKept]) heard();
  return true;
}

// The accounts read on this page that chose no language, as one that came by an invitation to a file has none.
const choseNone = new Set<string>();

/** Keeps for this page that an account's language was read and it chose none: it reads in the browser's. */
export function keepNoLanguageChosen(userId: string): void {
  if (choseNone.has(userId)) return;
  choseNone.add(userId);
  for (const heard of [...hearsKept]) heard();
}

/** Whether the language an account reads in is known on this page: kept by this browser, or read here with none chosen. */
export const accountLanguageKnown = (userId: string): boolean => hasCachedLanguagePreference(userId) || choseNone.has(userId);

const hearsKept = new Set<() => void>();

/** Hears each time an account's language is known anew on this page, read or chosen (another tab's is read here too: accountLanguage.ts). Answers the way to stop. */
export function onLanguageKept(heard: () => void): () => void {
  hearsKept.add(heard);
  return () => void hearsKept.delete(heard);
}
