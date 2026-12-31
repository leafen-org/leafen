import { tiptapNodeViewPortals } from "./scripts/tiptap-node-view-portals.mjs";
import { portalsIntoOverlayRoot } from "./scripts/portals-overlay-root.mjs";
import { boxesApart } from "./scripts/boxes-apart.mjs";
import { tiptapSelectionCache } from "./scripts/tiptap-selection-cache.mjs";
import { tiptapDeleteSelectionMarks } from "./scripts/tiptap-delete-selection-marks.mjs";
import { tiptapUniqueIdDuplicates } from "./scripts/tiptap-unique-id-duplicates.mjs";
import { prosemirrorUnfocusedSelection } from "./scripts/prosemirror-unfocused-selection.mjs";
import { reactEditorSelection } from "./scripts/react-editor-selection.mjs";
import { prismStartScriptLookup } from "./scripts/prism-start-script-lookup.mjs";
import { yjsRootTypeKeyLookup } from "./scripts/yjs-root-type-key-lookup.mjs";
import react from "@vitejs/plugin-react";
import { resolve } from "node:path";
import { defineConfig, searchForWorkspaceRoot, type Plugin } from "vite";

import { writeServiceWorkerPrecache } from "./scripts/generate-sw-precache.mjs";
import { startChunks } from "./scripts/start-chunks.mjs";
import { composedSheetImports } from "./scripts/composed-sheets-once.mjs";
import { firstScreenSplit, shippedStyleRules } from "./scripts/shipped-bundle-rules.mjs";
import { firstScreenFontPreload } from "./scripts/first-screen-font-preload.mjs";
import { pageOwnParts } from "./scripts/page-own-parts.mjs";
import { appIconAddressesPlugin } from "./scripts/app-icon-addresses.mjs";
import { pdfPictureScripts } from "./scripts/pdf-picture-scripts.mjs";
import { carriedDocumentFaces, carriedLocaleBundles } from "./scripts/carried-parts.mjs";
import { wholeModule, wholeModules } from "../shared-web/build/wholeModules.mjs";

// The worker's precache list and build generation go into the folder the
// build wrote, wherever --outDir put it.
function serviceWorkerPrecache(): Plugin {
  return {
    name: "leafen-sw-precache",
    apply: "build",
    writeBundle(options) {
      if (options.dir) writeServiceWorkerPrecache(options.dir);
    },
  };
}

// The release puts the organization module's entry ahead of the app's, so
// the module attaches before the app starts; LEAFEN_CORE=1 builds the core
// alone, which never imports the module.
function organizationModuleEntry(): Plugin {
  return {
    name: "leafen-organization-module",
    // Before the build reads the page's scripts as its entries.
    transformIndexHtml: {
      order: "pre",
      handler(html) {
        if (process.env.LEAFEN_CORE === "1") return html;
        return html.replace(
          '<script type="module" src="/src/main.tsx"></script>',
          '<script type="module" src="/src/organization/entry.ts"></script>\n    <script type="module" src="/src/main.tsx"></script>',
        );
      },
    },
  };
}

// The page's own loading screen (index.html's boot-screen) draws before the
// app's styles have come: the page fetches them without waiting on them, and
// the app applies them and waits for them before it draws anything
// (appStyles.ts). Read in the head, or even in the body, 984 KB of styles
// held a slow network's first visit blank seven seconds, the boot screen
// with it (2026-11-06).
function stylesAfterBootScreen(): Plugin {
  return {
    name: "leafen-styles-after-boot-screen",
    apply: "build",
    transformIndexHtml: {
      order: "post",
      handler(html) {
        if (!html.includes('id="boot-screen"')) return html;
        return html.replace(/<link rel="stylesheet"([^>]*)>/g, '<link rel="preload" as="style" data-app-style$1>');
      },
    },
  };
}

// The class names CSS modules get, letter for letter the default's (postcss-modules: the name, a hash of the whole
// sheet, the line it is first on), with the sheet's hash worked out once: the default works it out again for every
// class, a quarter of the build's time over 929 sheets.
const sheetHash = { css: "", hash: "" };
function scopedClassName(name: string, _file: string, css: string) {
  if (css !== sheetHash.css || !sheetHash.hash) {
    let hash = 5381;
    for (let i = css.length; i > 0; i -= 1) hash = (hash * 33) ^ css.charCodeAt(i - 1);
    sheetHash.css = css;
    sheetHash.hash = (hash >>> 0).toString(36).slice(0, 5);
  }
  const at = css.indexOf(`.${name}`);
  return `_${name}_${sheetHash.hash}_${css.slice(0, Math.max(at, 0)).split(/[\r\n]/).length}`;
}

export default defineConfig({
  css: { modules: { generateScopedName: scopedClassName } },
  plugins: [tiptapSelectionCache(), tiptapDeleteSelectionMarks(), prosemirrorUnfocusedSelection(), reactEditorSelection(),
    prismStartScriptLookup(), yjsRootTypeKeyLookup(), tiptapUniqueIdDuplicates(),
    tiptapNodeViewPortals(), portalsIntoOverlayRoot(), boxesApart(),
    // A way through the screens said in a line is drawn whole (shared-web/src/waysWhole).
    react({ jsxImportSource: "@waysWhole" }), serviceWorkerPrecache(), organizationModuleEntry(),
    stylesAfterBootScreen(),
    // The face every first screen draws in, asked for as the page is read (first-screen-font-preload.mjs).
    firstScreenFontPreload(__dirname),
    // What the loading screen needs, in the page itself (page-own-parts.mjs).
    pageOwnParts(__dirname),
    // The app's icons at addresses that change with their pictures (app-icon-addresses.mjs).
    appIconAddressesPlugin(__dirname),
    // What unpacks a PDF's scanned pictures with no WebAssembly (pdf-picture-scripts.mjs).
    pdfPictureScripts(__dirname),
    // What ships keeps the hover, height and first-screen rules (shipped-bundle-rules.mjs).
    shippedStyleRules(), firstScreenSplit(__dirname),
    // A sheet composed from ships once, ahead of the sheets that compose from it (composed-sheets-once.mjs).
    composedSheetImports(resolve(__dirname, "src")),
    // An app carrying some of the screens' parts keeps only its language bundles and faces (carried-parts.mjs).
    carriedLocaleBundles(), carriedDocumentFaces(),
    // Each module reads only whole: one a browser kept cut short is found wherever it was cut (wholeModules.mjs).
    wholeModules()],
  resolve: {
    alias: { "@": resolve(__dirname, "src"), "@waysWhole": resolve(__dirname, "../shared-web/src/waysWhole") },
    // React too for the shared layer's parts the pages draw (shared-web), which
    // import it from outside this folder: one React, this app's.
    dedupe: ["yjs", "react", "@phosphor-icons/react"],
  },
  build: {
    manifest: true,
    // The styles are written for browsers that read :has(): Chrome, Edge and
    // Safari read it before the default target's versions, Firefox from 121.
    // Told Firefox 114, the minifier made each selector list holding a :has()
    // one :is(), every selector in it taking the list's highest specificity
    // and leaving the browser's lookup by class and its ancestor filter
    // (2026-12-12). The scripts keep the default target.
    cssTarget: ["chrome111", "edge111", "firefox121", "safari16.4", "ios16.4"],
    // Vite gzips every output file only to print a size table; nothing reads it, so builds skip it.
    reportCompressedSize: false,
    // The code a start needs in a few files, not hundreds (start-chunks.mjs).
    rolldownOptions: { output: { codeSplitting: startChunks(resolve(__dirname, "src")) } },
  },
  // What draws a diagram runs in a document of its own (components/editor/diagramFrame.ts), so it is built apart, in
  // files a script tag there loads; the offline list keeps them by this name (generate-sw-precache.mjs).
  worker: {
    format: "es",
    rolldownOptions: { output: { entryFileNames: "assets/diagram-[name]-[hash].js", chunkFileNames: "assets/diagram-[name]-[hash].js", ...wholeModule } },
  },
  server: {
    port: 3000,
    strictPort: true,
    // The thin layer every app on the server shares lives beside the app (shared-web).
    fs: { allow: [searchForWorkspaceRoot(__dirname), resolve(__dirname, "../shared-web")] },
    // The server serves the third-party notices of its own edition (embed.go).
    proxy: { "/api": "http://127.0.0.1:8787", "/THIRD-PARTY-NOTICES.txt": "http://127.0.0.1:8787" },
  },
});
