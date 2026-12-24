import { parseEmojiCatalog, type EmojiCatalog, type EmojiNames, type RawEmojiCatalog } from "./emojiCatalogModel";

// The catalog in a screen language: the catalog's file once, and that
// language's names and words when it isn't Korean or English
// (scripts/generate-emoji-names.mjs), each read when a picker first needs it.

const nameTables = import.meta.glob<EmojiNames>(["./emojiNames/*.json", "!./emojiNames/manifest.json"], { import: "default" });

let file: Promise<RawEmojiCatalog> | null = null;
const loading = new Map<string, Promise<EmojiCatalog>>();
const loaded = new Map<string, EmojiCatalog>();

function catalogFile() {
  file ??= import("./emojiCatalog.generated.json")
    .then((module) => module.default as unknown as RawEmojiCatalog)
    .catch((error: unknown) => {
      file = null;
      throw error;
    });
  return file;
}

/**
 * The catalog as a screen language reads it, read once. Names that don't
 * come leave it English, read again when a picker next opens.
 */
export function loadEmojiCatalog(language: string): Promise<EmojiCatalog> {
  const pending = loading.get(language);
  if (pending) return pending;
  const table = nameTables[`./emojiNames/${language}.json`];
  const next = Promise.all([catalogFile(), table ? table().catch(() => null) : undefined]).then(([raw, names]) => {
    const catalog = parseEmojiCatalog(raw, language, names ?? undefined);
    if (names === null) loading.delete(language);
    else loaded.set(language, catalog);
    return catalog;
  }, (error: unknown) => {
    loading.delete(language);
    throw error;
  });
  loading.set(language, next);
  return next;
}

/** The catalog once read, so a picker opened again draws it in its first frame. */
export function loadedEmojiCatalog(language: string) {
  return loaded.get(language) ?? null;
}
