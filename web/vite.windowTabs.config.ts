import react from "@vitejs/plugin-react";
import { resolve } from "node:path";
import { defineConfig, type Plugin } from "vite";
import { wholeModules } from "../shared-web/build/wholeModules.mjs";

// The row of tabs of the app's window (window-tabs.html), built by itself
// beside the app, into the app's folder: a page of some tens of kilobytes the
// window opens with, which the app's own first screens, and what is checked
// of them, know nothing of.

// An import that leads into the app's own screens, even one no press of the
// row's ever takes, brings a copy of all of their words in every language,
// some hundred megabytes, into every build and installer (one name read from
// the pages' router did). The build stops there instead.
const ownWordsAlone: Plugin = {
  name: "leafen-window-tabs-own-words",
  generateBundle(_, bundle) {
    const taken = Object.values(bundle).flatMap((file) => (file.type === "chunk" ? file.moduleIds : []))
      .filter((id) => /\/src\/locales\//u.test(id) && !id.endsWith("/windowTabs.json"));
    if (taken.length) this.error(`The row of tabs takes ${taken.length} files of the app's words besides its own (windowTabs.json), ${taken[0]} among them: something under src/components/windowTabs or src/lib/windowTabs imports a module that leads to src/i18n. Take what it needs from a module that doesn't.`);
  },
};

export default defineConfig({
  plugins: [react(), ownWordsAlone, wholeModules()],
  resolve: { alias: { "@": resolve(__dirname, "src") }, dedupe: ["react"] },
  publicDir: false,
  build: {
    emptyOutDir: false,
    assetsDir: "assets/window-tabs",
    cssTarget: ["chrome111", "edge111", "safari16.4"],
    reportCompressedSize: false,
    rolldownOptions: { input: resolve(__dirname, "window-tabs.html") },
  },
});
