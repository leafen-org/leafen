import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

import { withEmptyModules } from "../../shared-web/build/appFiles.mjs";

// What the page's own loading screen needs comes in the page itself, not as
// files asked of the server beside the app's code: asked for, a request that
// failed or stalled left the screen with a broken picture and no word
// (2026-11-25, a NAS page in an app's browser), and the script that says so
// failed with the rest when the network went right after the page.
//
// - The mark: the same file (public/icon-96.png) as the picture's data, so
//   the screens the app draws while it starts and signs in take it from
//   there too (lib/pageMark.ts) and nothing on the first screens asks for it.
// - The first script (public/theme-init.js): its text in the page, which the
//   server's policy lets run by its hash (internal/app/document_page_scripts.go).
//   The file stays in the build for a page an older build left in a tab.
// - The loading screen's words in every language the app speaks, put into
//   that script, in the page and in the file the build keeps: each
//   language's src/locales/<language>/bootScreen.json, which the
//   translations fill as they fill the app's other words. A language without
//   them yet is listed with none, so the script knows it as one the app
//   speaks and says English's there, as the app would.

const MARK = 'data-page-mark src="/icon-96.png"';
const FIRST_SCRIPT = '<script src="/theme-init.js"></script>';
const BOOT_WORDS = /\/\*__LEAFEN_BOOT_WORDS__\*\/ \{\}/g;
// In the order the script reads them (theme-init.js WORD_ORDER).
const BOOT_WORD_KEYS = ["connecting", "away", "retry"];

/** Each language's loading screen words, [connecting, away, retry], "" for one it lacks. */
export function bootScreenWords(webRoot) {
  const locales = resolve(webRoot, "src/locales");
  const words = {};
  const languages = readdirSync(locales, { withFileTypes: true })
    // A language the app speaks has its catalog's wrapper beside its folder (i18n/index.ts).
    .filter((entry) => entry.isDirectory() && existsSync(resolve(locales, `${entry.name}.ts`)))
    .map((entry) => entry.name)
    .sort();
  for (const language of languages) {
    const file = resolve(locales, language, "bootScreen.json");
    const catalog = existsSync(file) ? JSON.parse(readFileSync(file, "utf8")) : {};
    const said = BOOT_WORD_KEYS.map((key) => (typeof catalog[key] === "string" ? catalog[key] : ""));
    words[language] = said.some(Boolean) ? said : [];
  }
  if (!words.en || words.en.some((word) => !word)) {
    throw new Error(`page-own-parts: src/locales/en/bootScreen.json must say ${BOOT_WORD_KEYS.join(", ")}: the loading screen says English's where a language lacks one`);
  }
  return words;
}

/** theme-init.js with the loading screen's words in it. */
export function firstScriptText(webRoot, source = readFileSync(resolve(webRoot, "public/theme-init.js"), "utf8")) {
  const places = source.match(BOOT_WORDS)?.length ?? 0;
  if (places !== 1) throw new Error(`page-own-parts: theme-init.js should hold its words' place, /*__LEAFEN_BOOT_WORDS__*/ {}, once; found ${places}`);
  const script = withEmptyModules(source).replace(BOOT_WORDS, () => `/*__LEAFEN_BOOT_WORDS__*/ ${JSON.stringify(bootScreenWords(webRoot))}`);
  if (script.includes("</script")) throw new Error("page-own-parts: theme-init.js can't hold </script");
  return script;
}

export function pageOwnParts(webRoot) {
  return {
    name: "leafen-page-own-parts",
    transformIndexHtml: {
      order: "pre",
      handler(html) {
        if (!html.includes('id="boot-screen"')) return html;
        if (!html.includes(MARK)) throw new Error(`page-own-parts: the loading screen's picture no longer reads ${MARK}`);
        if (!html.includes(FIRST_SCRIPT)) throw new Error(`page-own-parts: the page no longer reads ${FIRST_SCRIPT}`);
        const mark = readFileSync(resolve(webRoot, "public/icon-96.png")).toString("base64");
        const script = firstScriptText(webRoot);
        return html
          .replace(MARK, `data-page-mark src="data:image/png;base64,${mark}"`)
          .replace(FIRST_SCRIPT, () => `<script>${script}</script>`);
      },
    },
    // The file a page of an older build asks for says the same words.
    writeBundle(options) {
      if (!options.dir) return;
      const file = resolve(options.dir, "theme-init.js");
      if (existsSync(file)) writeFileSync(file, firstScriptText(webRoot, readFileSync(file, "utf8")));
    },
  };
}
