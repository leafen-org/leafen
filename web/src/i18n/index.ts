// react-i18next runtime setup.
//
// English (src/locales/en) is the SOURCE OF TRUTH; every other language is a
// translation catalog tracked against it (staleness detected by
// scripts/i18n-status.mjs). Namespace files are auto-discovered by each
// src/locales/<lang>.ts wrapper; the wrappers themselves are auto-discovered by
// the Vite glob below. Adding a namespace needs no runtime change. Translation
// target wrappers may exist before a language is released in the selector.
//
// Locale selection: an authenticated account's server preference is mirrored
// into an account-scoped local cache for first paint. Public shares, signed-out
// visitors and anonymous sessions ignore that cache and follow the browser (or
// the language chosen on the first screen before any account here). The phone
// app reads in its device's language, an account's own coming after it
// (resolvedLanguageForPreference), and follows the device's as it changes
// (followDeviceLanguage).
// Browser tags are normalized to a released catalog before i18next starts so
// script/region variants remain intact.
import i18next, { type BackendModule, type PostProcessorModule, type ReadCallback } from "i18next";
import { initReactI18next } from "react-i18next";
import {
  browserLanguage,
  cacheLanguagePreference,
  canonicalLanguageTag,
  documentDirectionForLanguage,
  normalizeLanguagePreference,
  resolvedLanguageForPreference,
  resolveSupportedLanguage,
  storedLanguagePreference,
  SUPPORTED_LANGUAGES,
} from "./languages";
import { readFromStart } from "../../../shared-web/src/countedWords";
import { readWriting } from "../../../shared-web/src/languageWriting";
import { waysIn } from "../../../shared-web/src/waysWhole/ways";
import { fetchAhead } from "@/lib/startSettled";
import { englishAllHere, loadEnglishAlsoRead } from "./englishAlsoRead";
import { declareLocaleFontFaces } from "@/lib/localeFontFaces";
import { carriedLanguage, carryLanguage, firstRunLanguage } from "@/lib/firstRunLanguage";
import { loadPageAgainBeforeDrawn } from "@/lib/appFileAgain";
import { codeAsPageStands } from "@/lib/screenLoad";
import { reloadKeepingPlace } from "@/lib/reloadKeepingPlace";
import { countFormatter } from "@/lib/i18n";
import { appReadsFromRight } from "@/lib/textDirection";
import { isPhoneApp } from "@/lib/packagedOrigins";
import { particlesThatFit } from "./particlesThatFit";
import { isolateSizes } from "./sizeRuns";
import { rootPagesPath } from "@/lib/pagesAddressSpace.mjs";

type LanguageCatalogs = Record<string, Record<string, unknown>>;
type LanguageCatalogModule = { catalogs: LanguageCatalogs };

const languageModules = import.meta.glob<LanguageCatalogModule>("../locales/*.ts");

// A line not yet translated into a right-to-left language shows in English.
// It is set apart as its own run, or its full stop jumps to the line's front
// (".Scheduled backups…").
const isolateFallback: PostProcessorModule = {
  type: "postProcessor",
  name: "isolateFallback",
  process(value: string, _key: string | string[], options: { copied?: boolean; i18nResolved?: { usedLng?: string } }, translator: { language?: string }) {
    const shown = translator?.language ?? "", used = options?.i18nResolved?.usedLng;
    return used && used !== shown && !options.copied && documentDirectionForLanguage(shown) === "rtl" ? `\u2068${value}\u2069` : value;
  },
};
// A line that begins with a name is the app's all the same, read as the screen is where its words find their own way.
const linesReadFromStart: PostProcessorModule = {
  type: "postProcessor",
  name: "linesReadFromStart",
  process: (value: string) => (appReadsFromRight() ? readFromStart(value) : value),
};
const languageLoaders = new Map<string, () => Promise<LanguageCatalogModule>>();
const languageLoadersByLower = new Map<string, () => Promise<LanguageCatalogModule>>();
for (const [path, loader] of Object.entries(languageModules)) {
  const language = /\/locales\/([^/]+)\.ts$/.exec(path)?.[1];
  if (language) {
    languageLoaders.set(language, loader);
    languageLoadersByLower.set(language.toLowerCase(), loader);
  }
}

const DEFAULT_NS = "common";

// Which language a person reads, the phone app's its device's, is decided once
// for every app (languages.ts); this module loads the documents' words for it.
export {
  browserLanguage,
  cacheLanguagePreference,
  currentLanguagePreference,
  documentDirectionForLanguage,
  hasCachedLanguagePreference,
  isSelectableLanguagePreference,
  languageStorageKey,
  resolvedLanguageForPreference,
  resolveSupportedLanguage,
  SUPPORTED_LANGUAGES,
} from "./languages";

const catalogPromises = new Map<string, Promise<LanguageCatalogs>>();
// A language whose catalog didn't come is asked for anew when next needed (a
// browser that keeps the failure fails it again); before the app first draws,
// the page loads once more for it instead (appFileAgain.ts), waiting for that
// rather than drawing every word as its key.
function loadLanguageCatalogs(language: string) {
  const resolved = resolveSupportedLanguage([language]);
  const cacheKey = resolved.toLowerCase();
  const cached = catalogPromises.get(cacheKey);
  if (cached) return cached;
  const loader = languageLoadersByLower.get(cacheKey);
  const request: Promise<LanguageCatalogs> = loader
    // The browser writes the language's days and numbers by then too (languageWriting.ts).
    ? Promise.all([codeAsPageStands(loader), readWriting(resolved)]).then(([{ catalogs }]) => {
      waysIn(catalogs);
      return catalogs;
    }, async (error: unknown) => {
      if (catalogPromises.get(cacheKey) === request) catalogPromises.delete(cacheKey);
      if (await loadPageAgainBeforeDrawn()) await new Promise<never>(() => {});
      throw error;
    })
    : Promise.resolve({} as LanguageCatalogs);
  catalogPromises.set(cacheKey, request);
  return request;
}

// The screens drawn outside the signed-in app follow the browser: a share's
// page always (App.tsx), and a form's link to one signed out. Every other
// address is the app's and speaks the account's language — a form's link
// signed in too, which opens as a page of the app (MemberFormPage) — as the
// app's account step holds it to (applyAccountLanguage), so the two never
// disagree (2026-11-09: a phone in English reloaded a Korean account's form
// link every second, each load starting in English again).
export function shouldUseAccountLanguagePreference(path: string, signedIn = false): boolean {
  // Under the pages' own /pages/ as at the root's address (pagesAddressSpace.mjs).
  const pathname = rootPagesPath(path);
  if (/^\/share\/[^/?#]+\/?$/u.test(pathname)) return false;
  return signedIn || (pathname !== "/form" && !pathname.startsWith("/form/"));
}

/**
 * The phone app follows its device's language, from i18next's start on: one
 * changed while the app was away (or, on a device that tells, while it
 * shows) brings the page to it as the app comes back, as an account's
 * language changed elsewhere does (applyAccountLanguage).
 */
let followingDevice = false;
function followDeviceLanguage(): void {
  if (followingDevice || !isPhoneApp() || typeof window === "undefined") return;
  followingDevice = true;
  const follow = () => {
    if (document.visibilityState === "hidden" || !i18next.isInitialized) return;
    const language = browserLanguage();
    if (language === i18next.resolvedLanguage) return;
    if (claimLanguageReload(language)) reloadKeepingPlace();
    else void switchLanguage(language).catch(() => undefined);
  };
  window.addEventListener("languagechange", follow);
  document.addEventListener("visibilitychange", follow);
}

/**
 * The language a screen without an account reads in: the one chosen on the
 * first screen before any account here (lib/firstRunLanguage.ts), else the
 * one of the person adding an account in this tab (carryLanguageToAddedAccount),
 * else this device's.
 */
export function signedOutLanguage(): string {
  const chosen = normalizeLanguagePreference(firstRunLanguage() || carriedLanguage());
  return chosen && chosen !== "system" ? chosen : browserLanguage();
}

/**
 * Someone signed in starts adding an account: its screens before it has a
 * language — another server's sign-in or invitation, a setup — read in the one
 * this account chose, not the device's, which it takes without a language step
 * (lib/firstRunLanguage.ts languageChosenAhead). One following the device carries none.
 */
export function carryLanguageToAddedAccount(userId: string): void {
  const preference = storedLanguagePreference(userId);
  if (preference && preference !== "system") carryLanguage(preference);
}

const resourceBackend: BackendModule = {
  type: "backend",
  init: () => {},
  read(language: string, namespace: string, callback: ReadCallback) {
    loadLanguageCatalogs(language)
      .then((catalogs) => callback(null, (catalogs[namespace] ?? {}) as Parameters<ReadCallback>[1]))
      .catch((error) => callback(error, false));
  },
};

// i18next starts once; a page that needs it before it knows its account (the
// packaged app's starting screen) starts it early, and a later call moves to
// the language that account asks for.
let initialization: Promise<unknown> | null = null;

export async function initI18n(userIdHint = ""): Promise<unknown> {
  const useAccountPreference = typeof window !== "undefined"
    ? shouldUseAccountLanguagePreference(window.location.pathname, Boolean(userIdHint))
    : false;
  const preference = useAccountPreference
    ? storedLanguagePreference(userIdHint)
    : undefined;
  const language = isPhoneApp() ? browserLanguage() : preference && preference !== "system" ? preference : signedOutLanguage();
  if (initialization) {
    const started = await initialization.then(() => true, () => false);
    if (!started) {
      initialization = null;
      return initI18n(userIdHint);
    }
    if (i18next.language !== language) await switchLanguage(language);
    return i18next;
  }
  initialization = startI18n(language);
  return initialization;
}

// Languages with every key translated (the English + Korean gate of the
// private i18n status check). They draw the first screen without English,
// the fallback for a key a translation lacks, and need no more of it than
// what a screen reads in English by name (englishAlsoRead).
const COMPLETE_LANGUAGES = new Set(["en", "ko"]);

// The English a screen in another complete language reads by name
// (englishAlsoRead.ts) follows alone, over the network once the page's start
// has settled (startSettled.ts), or sooner for a search that reads it — not
// English's whole catalog, which a Korean page fetched (775 KB of script) and
// kept (4 MB of its memory) with no line to show from it (2026-11-14).
let englishFallback: Promise<void> | null = null;

async function startI18n(language: string): Promise<unknown> {
  // Both catalogs a screen needs are fetched in parallel and seeded into
  // i18next, so its backend does not request either a second time.
  const complete = COMPLETE_LANGUAGES.has(language.toLowerCase());
  const [sourceCatalogs, activeCatalogs] = await Promise.all([
    complete && language !== "en" ? null : loadLanguageCatalogs("en"),
    loadLanguageCatalogs(language),
  ]);
  // English all here already is not added again as the language changes.
  if (sourceCatalogs) englishFallback = Promise.resolve();
  const namespaces = Object.keys(sourceCatalogs ?? activeCatalogs);
  // Until English arrives its namespaces stand empty, so i18next does not
  // fetch it before the first screen either.
  const english = sourceCatalogs ?? Object.fromEntries(namespaces.map((namespace) => [namespace, {}]));
  const started = await i18next
    .use(resourceBackend)
    .use(particlesThatFit)
    .use(isolateFallback)
    .use(isolateSizes)
    .use(linesReadFromStart)
    .use(countFormatter)
    .use(initReactI18next)
    .init({
      lng: language,
      fallbackLng: "en",
      supportedLngs: SUPPORTED_LANGUAGES,
      // Detection is normalized before init so full script/region codes use
      // the intended released catalog instead of being reduced to a base code.
      load: "currentOnly",
      nonExplicitSupportedLngs: false,
      ns: namespaces.length > 0 ? namespaces : [DEFAULT_NS],
      defaultNS: DEFAULT_NS,
      // English + the active locale are bundled into the initial resource
      // object above; every other released locale remains lazy-loadable when
      // tests or the live language preference switch calls changeLanguage.
      partialBundledLanguages: true,
      resources: {
        en: english,
        ...(language === "en" ? {} : { [language]: activeCatalogs }),
      },
      interpolation: { escapeValue: false, alwaysFormat: true },
      postProcess: ["particlesThatFit", "isolateSizes", "isolateFallback", "linesReadFromStart"],
      postProcessPassResolved: true,
      returnNull: false,
      // An empty line is a translation: words a language says nothing for
      // (English's "" after a link that Korean words around it, a menu
      // item's empty description) stay empty rather than show another
      // language's words or the key, as before i18next 27 made it false.
      returnEmptyString: true,
    });
  if (sourceCatalogs) englishAllHere();
  else fetchAhead(() => void loadEnglishAlsoRead());
  followDeviceLanguage();
  return started;
}

function loadEnglishFallback() {
  englishFallback ??= loadLanguageCatalogs("en").then((catalogs) => {
    for (const [namespace, strings] of Object.entries(catalogs)) {
      i18next.addResourceBundle("en", namespace, strings, true, true);
    }
    englishAllHere();
  }, () => { englishFallback = null; });
  return englishFallback;
}

/**
 * The words a screen shows in `language` before or as the page moves to it:
 * its catalog, and English's whole one where it is English or falls back to
 * it — a page started in another complete language holds only the English
 * the "/" menu reads (englishAlsoRead).
 */
export async function loadLanguageWords(language: string): Promise<void> {
  const lower = language.toLowerCase();
  await Promise.all([
    lower === "en" || !COMPLETE_LANGUAGES.has(lower) ? loadEnglishFallback() : undefined,
    i18next.loadLanguages(language),
  ]);
}

/** Moves the page to `language` once its words are here (loadLanguageWords). */
export async function switchLanguage(language: string): Promise<void> {
  await loadLanguageWords(language);
  await i18next.changeLanguage(language);
}

export function syncDocumentLanguage(language: string): void {
  if (typeof document === "undefined") return;
  const canonical = canonicalLanguageTag(language) || "en";
  document.documentElement.lang = canonical;
  document.documentElement.dir = documentDirectionForLanguage(canonical);
  declareLocaleFontFaces(canonical);
}

// Keep <html lang> and direction in sync with the active language (initial
// resolve + any manual switch) for CSS :lang(), layout and accessibility.
if (typeof document !== "undefined") {
  i18next.on("languageChanged", (lng) => {
    if (!COMPLETE_LANGUAGES.has(lng.toLowerCase())) void loadEnglishFallback();
    try {
      syncDocumentLanguage(lng);
    } catch {
      /* document may be unavailable in exotic contexts */
    }
  });
}

/**
 * Once no account is signed in here, the sign-in screen speaks this device's
 * language, as a fresh load does, not the signed-out account's (2026-11-07:
 * the next person on a shared device met the last one's language); the
 * sign-in page asks it as it opens, however that sign-in ended. A server
 * not set up yet has had nobody sign in on it, so its setup screen does too,
 * whatever account this browser remembers from an earlier server at the same
 * address (2026-11-18); it waits for the words before drawing. A language
 * chosen on the first screen before any account stands for this device's
 * until an account has one (signedOutLanguage).
 */
export async function returnToDeviceLanguage(): Promise<void> {
  const language = signedOutLanguage();
  if (i18next.language !== language) await switchLanguage(language);
}

export function setLanguagePreference(pref: string, userId = ""): void {
  const resolved = normalizeLanguagePreference(pref);
  if (!resolved) return;
  void applyAccountLanguage(userId, resolved);
}

const LANGUAGE_RELOAD_KEY = "leafen:language-reload";

/**
 * Brings the page to an account's language, kept for the loads after. It
 * reloads so EVERY surface renders in it — many option/label arrays bake
 * their strings in at module-evaluation time and would not re-localize on a
 * live changeLanguage — when the next load reads it at this address
 * (shouldUseAccountLanguagePreference) and storage kept it. Otherwise, or
 * when this tab's last reload for it didn't bring it, the page switches in
 * place: applying a language reloads at most once and never loops.
 * The reload keeps the place, as any the app makes (reloadKeepingPlace):
 * the account's language read late, on a slow server, came after an
 * address's window had opened over the root — "/settings?section=import",
 * the settings window over "/" — and a plain reload of "/" opened the
 * start page instead, without the window (2026-11-29, a server 300 ms away
 * after the language was changed elsewhere).
 * Resolves true once the page reads in the language, and false at once
 * when a reload brings it: the screen that waits on it then draws nothing
 * more in the language the page had (2026-11-19: the first run's next
 * step named the tab in Korean, kept through the reload, for half a second
 * after English was chosen).
 */
export function applyAccountLanguage(userId: string, pref: string): Promise<boolean> {
  if (typeof window === "undefined") return Promise.resolve(true);
  const persisted = cacheLanguagePreference(userId, pref);
  const language = resolvedLanguageForPreference(pref);
  if (language === i18next.resolvedLanguage) {
    forgetLanguageReload();
    return Promise.resolve(true);
  }
  if (persisted && shouldUseAccountLanguagePreference(window.location.pathname, true) && claimLanguageReload(language)) {
    reloadKeepingPlace();
    return Promise.resolve(false);
  }
  // Its words not here, the page goes on in the language it has.
  return switchLanguage(language).then(() => true, () => true);
}

// A tab notes the language it reloads for; finding the note again, with the
// language still not here, it doesn't reload a second time.
function claimLanguageReload(language: string): boolean {
  try {
    if (sessionStorage.getItem(LANGUAGE_RELOAD_KEY) === language) {
      sessionStorage.removeItem(LANGUAGE_RELOAD_KEY);
      return false;
    }
    sessionStorage.setItem(LANGUAGE_RELOAD_KEY, language);
    return true;
  } catch {
    return false;
  }
}

function forgetLanguageReload(): void {
  try {
    sessionStorage.removeItem(LANGUAGE_RELOAD_KEY);
  } catch {
    // Nothing noted where nothing can be.
  }
}

export { i18next };
