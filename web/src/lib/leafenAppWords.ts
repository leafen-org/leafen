// Leafen's own apps — the built-in ones and those of Leafen's catalog — name
// things in English and Korean in their manifests; the web app's catalogs
// carry those words as the namespace builtinApps
// (scripts/generate-builtin-app-words.mjs), which every other language
// translates. A screen in another language finds an app's words there by
// their English, wherever they reach it (the app list, a menu's action, a
// setting's name), so an app's description on a German screen is German
// once translated, not English (2026-11-29). Any other app's words, and
// words no catalog has, read as the app gave them.
import i18next from "i18next";

const NAMESPACE = "builtinApps";

let indexed: unknown = null;
let keysByEnglish = new Map<string, string>();

// English words to their keys, worked out again when English's catalog changes (it arrives after the first screen).
function keyFor(english: string): string | undefined {
  const bundle = i18next.getResourceBundle?.("en", NAMESPACE) as Record<string, unknown> | undefined;
  if (bundle !== indexed) {
    indexed = bundle;
    keysByEnglish = new Map();
    const walk = (node: Record<string, unknown>, prefix: string) => {
      for (const [key, value] of Object.entries(node)) {
        // What an app's data is named is the server's to say (a column, an option: "Table", a game's).
        if (key === "dataNames") continue;
        const id = prefix ? `${prefix}.${key}` : key;
        if (typeof value === "string") {
          if (!keysByEnglish.has(value)) keysByEnglish.set(value, id);
        } else if (value && typeof value === "object") walk(value as Record<string, unknown>, id);
      }
    };
    if (bundle) walk(bundle, "");
  }
  return keysByEnglish.get(english);
}

/** A Leafen app's English words in `language`, from its catalog; undefined for words not Leafen's apps'. */
export function leafenAppWords(english: string, language: string): string | undefined {
  if (!english) return undefined;
  const key = keyFor(english);
  if (!key || !i18next.exists(`${NAMESPACE}:${key}`, { lng: language })) return undefined;
  return String(i18next.t(`${NAMESPACE}:${key}`, { lng: language }));
}

/**
 * An app's words in the reader's language: its own, else, for Leafen's own
 * apps, their catalog's in that language, else its English, else its first.
 */
export function appText(text: Record<string, string>, language: string) {
  const base = language.split("-")[0];
  const own = text[language] ?? text[base];
  if (own !== undefined) return own;
  const english = text.en ?? Object.values(text)[0] ?? "";
  return (text.en !== undefined ? leafenAppWords(text.en, language) : undefined) ?? english;
}

const SCREENS = "appScreens";
type Words = Record<string, unknown>;

// A language's words over English's, where a language lacks one.
function over(english: unknown, own: unknown): Words {
  const made: Words = { ...(english && typeof english === "object" ? english as Words : {}) };
  for (const [key, value] of Object.entries(own && typeof own === "object" ? own as Words : {})) {
    made[key] = value && typeof value === "object" ? over(made[key], value) : value;
  }
  return made;
}

// The light view's words (internal/app/documentpreview/light.js) — Leafen's
// file preview's, which the Office Editor's package carries too — by the
// names it reads them under: one translation for both.
const LIGHT_WORDS = {
  zoom: "blockItem:file.previewZoom", zoomIn: "blockItem:file.previewZoomIn", zoomOut: "blockItem:file.previewZoomOut",
  pickCell: "blockItem:file.previewPickCell", sheetsLeft: "blockItem:file.previewSheetsLeft", sheetsRight: "blockItem:file.previewSheetsRight",
  unreadable: "blockItem:file.previewSheetUnreadable", unreadableWhy: "blockItem:file.previewSheetUnreadableWhy",
  noSlides: "blockItem:file.previewNoSlides",
  unseenHere: "blockItem:file.previewUnseenHere", unseenCharts: "blockItem:file.previewUnseenCharts", unseenPictures: "blockItem:file.previewUnseenPictures",
  unseenShapes: "blockItem:file.previewUnseenShapes", unseenSlicers: "blockItem:file.previewUnseenSlicers", unseenControls: "blockItem:file.previewUnseenControls",
  unseenObjects: "blockItem:file.previewUnseenObjects", unseenRules: "blockItem:file.previewUnseenRules", chartSeries: "blockItem:file.previewChartSeries",
} as const;

/**
 * The words one of Leafen's own apps shows on its own screen, in the
 * reader's language, as an app's frame is handed them when it connects
 * (context.words; the apps' screen-words.js): its own under `app`, the
 * shared screen modules' under `shared`, from the catalogs' appScreens —
 * Leafen's own apps kept Korean and English in their screens, so every
 * other language read them in English (2026-11-29).
 */
export function leafenAppScreenWords(slug: string): { app: Words; shared: Words } {
  const language = i18next.resolvedLanguage ?? i18next.language;
  const english = (i18next.getResourceBundle?.("en", SCREENS) ?? {}) as Words;
  const own = (language === "en" ? {} : i18next.getResourceBundle?.(language, SCREENS) ?? {}) as Words;
  const of = (name: string) => over(english[name], own[name]);
  const light = Object.fromEntries(Object.entries(LIGHT_WORDS).map(([name, key]) => [name, String(i18next.t(key, { lng: language }))]));
  return { app: of(slug), shared: { outsideAddress: of("outsideAddress"), unopened: of("unopened"), typedAhead: of("typedAhead"), appFailure: of("appFailure"), light } };
}

/**
 * The words a frame's context carries for an app: Leafen's own apps' only —
 * the built-in ones and those Leafen makes for its catalog, whose maker is
 * Leafen. Only those apps read them, and they are no secret: another app
 * naming Leafen its maker gains a few words it doesn't read. An app of
 * Leafen's the catalogs hold no words for — one Leafen no longer makes, kept
 * where it was installed — is handed none, so its screen keeps the words its
 * package carries rather than reading empty ones.
 */
export function appScreenContext(app: { slug: string; builtin?: boolean; developer?: { name?: string } }): { words?: { app: Words; shared: Words } } {
  if (!app.builtin && app.developer?.name !== "Leafen") return {};
  const words = leafenAppScreenWords(app.slug);
  return Object.keys(words.app).length > 0 ? { words } : {};
}
