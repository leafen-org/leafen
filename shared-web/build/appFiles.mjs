// What an app's build adds for keeping its build files whole in a browser
// (shared-web/src/appFiles.ts): the sizes of its files, which a copy a
// browser kept cut short is known by, and — for a service's screens — the
// first script that hears the start's files fail (shared-web/classic/
// app-files-again.js). Run by node as the apps build (their vite
// configurations and the documents' web/scripts/generate-sw-precache.mjs).
import { createHash } from "node:crypto";
import { readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

const FIRST_SCRIPT = readFileSync(new URL("../classic/app-files-again.js", import.meta.url), "utf8");
// The build list a service's screens measure against, beside their page.
const LIST = "app-files.json";

/**
 * Every file a build wrote under its assets/ folder, kept or not, by the
 * address it is served at under `base` ("/", "/messenger/"), with its size
 * in bytes: what a browser read of it is measured against.
 */
export function buildFileSizes(dist, base) {
  return Object.fromEntries(readdirSync(resolve(dist, "assets"), { withFileTypes: true })
    .filter((entry) => entry.isFile()).map((entry) => entry.name).sort()
    .map((name) => [`${base}assets/${name}`, statSync(resolve(dist, "assets", name)).size]));
}

/**
 * A service's screens' build: the first script, a build file of their own
 * named by its bytes (assets/app-files-again-<hash>.js, so a device that
 * keeps the build files for opening without the server keeps it too), at the
 * head of the page before any of their code; and their build list,
 * app-files.json beside the page, naming every build file's size. `drawn` is
 * a selector of what the page holds once its app drew, for one that draws
 * elsewhere than in #root: until then a start file that failed loads the page
 * again, and after it never, as the person may be at work in it.
 */
export function appFilesAgain({ drawn } = {}) {
  const fileName = `assets/app-files-again-${createHash("sha256").update(FIRST_SCRIPT).digest("hex").slice(0, 10)}.js`;
  let base = "/";
  return {
    name: "leafen-app-files-again",
    apply: "build",
    configResolved(config) {
      base = config.base;
    },
    buildStart() {
      this.emitFile({ type: "asset", fileName, source: FIRST_SCRIPT });
    },
    transformIndexHtml: () => [{ tag: "script", attrs: { src: `${base}${fileName}`, ...(drawn ? { "data-drawn": drawn } : {}) }, injectTo: "head-prepend" }],
    writeBundle(options) {
      if (!options.dir) return;
      writeFileSync(resolve(options.dir, LIST), JSON.stringify({ sizes: buildFileSizes(options.dir, base) }) + "\n");
    },
  };
}
