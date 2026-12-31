// What an app's build adds for keeping its build files whole in a browser
// (shared-web/src/appFiles.ts): the sizes of its files, which a copy a
// browser kept cut short is known by, and — for a service's screens — the
// first script that hears the start's files fail (shared-web/classic/
// app-files-again.js). Run by node as the apps build (their vite
// configurations and the documents' web/scripts/generate-sw-precache.mjs).
import { readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { resolve, sep } from "node:path";
import { zstdDecompressSync } from "node:zlib";

const FIRST_SCRIPT = readFileSync(new URL("../classic/app-files-again.js", import.meta.url), "utf8");
const ASSETS_PLACE = '/*__LEAFEN_ASSETS__*/ "/assets/"';
const EMPTY_MODULES = readFileSync(new URL("../classic/empty-modules.js", import.meta.url), "utf8");
const EMPTY_MODULES_PLACE = "/*__LEAFEN_EMPTY_MODULES__*/ const emptyModules = () => Promise.resolve([]);";
const DRAWN_PLACE = '/*__LEAFEN_DRAWN__*/ "#root:not(:empty)"';
// The build list a service's screens measure against, beside their page.
const LIST = "app-files.json";

/**
 * Every file a build wrote under its assets/ folder and the folders in it,
 * kept or not, by the address it is served at under `base` ("/",
 * "/messenger/"), with its size in bytes: what a browser read of it is
 * measured against. One kept zstd-compressed (keptZstd.mjs) is served at its
 * name without ".zst", and read unpacked: its size is the unpacked one.
 */
export function buildFileSizes(dist, base) {
  const assets = resolve(dist, "assets");
  const sized = (name) => {
    const file = resolve(assets, name), address = name.split(sep).join("/");
    return address.endsWith(".zst") ? [address.slice(0, -4), zstdDecompressSync(readFileSync(file)).length] : [address, statSync(file).size];
  };
  return Object.fromEntries(readdirSync(assets, { recursive: true })
    .filter((name) => statSync(resolve(assets, name)).isFile()).map(sized).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
    .map(([name, size]) => [`${base}assets/${name}`, size]));
}

/**
 * A classic script as a page holds it: what the build knows put in its
 * places, and its words for whoever reads the source left out.
 *
 * @param {string} source
 * @param {Record<string, string>} places What stands in the source, by what it stands for.
 */
export function inPage(source, places) {
  let script = source;
  for (const [place, value] of Object.entries(places)) {
    if (script.split(place).length !== 2) throw new Error(`inPage: the script should hold ${place} once`);
    script = script.replace(place, () => value);
  }
  script = script.split("\n").map((line) => line.trim()).filter((line) => line && !line.startsWith("//") && !/^\/\*.*\*\/$/u.test(line)).join("\n");
  if (script.includes("</script")) throw new Error("inPage: a page's own script can't hold </script");
  return script;
}

/** A page's first script with what knows a start's empty modules in it (classic/empty-modules.js). */
export function withEmptyModules(source) {
  if (source.split(EMPTY_MODULES_PLACE).length !== 2) throw new Error("withEmptyModules: the script should hold the place of emptyModules once");
  return source.replace(EMPTY_MODULES_PLACE, () => inPage(EMPTY_MODULES, {}));
}

/**
 * A service's screens' build: the first script, in the page itself at its
 * head before any of their code — the server lets a page's own script run by
 * its hash (internal/webscreens), and as a file asked for it held the page
 * blank a round trip to the server longer —; and their build list,
 * app-files.json beside the page, naming every build file's size. `drawn` is
 * a selector of what the page holds once its app drew, for one that draws
 * elsewhere than in #root: until then a start file that failed loads the page
 * again, and after it never, as the person may be at work in it.
 */
export function appFilesAgain({ drawn } = {}) {
  let base = "/";
  return {
    name: "leafen-app-files-again",
    apply: "build",
    configResolved(config) {
      base = config.base;
    },
    transformIndexHtml: () => [{
      tag: "script",
      children: inPage(withEmptyModules(FIRST_SCRIPT), { [ASSETS_PLACE]: JSON.stringify(`${base}assets/`), [DRAWN_PLACE]: JSON.stringify(drawn || "#root:not(:empty)") }),
      injectTo: "head-prepend",
    }],
    writeBundle(options) {
      if (!options.dir) return;
      writeFileSync(resolve(options.dir, LIST), JSON.stringify({ sizes: buildFileSizes(options.dir, base) }) + "\n");
    },
  };
}
