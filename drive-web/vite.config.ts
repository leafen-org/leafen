import react from "@vitejs/plugin-react";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
import { defineConfig, searchForWorkspaceRoot, type Plugin } from "vite";
import { reportForm } from "../shared-web/build/reportForm.mjs";
import { servicePage } from "../shared-web/build/servicePage.mjs";
import { installedAppTitle } from "../shared-web/src/installedApp";
import { serviceFaviconLinks, serviceManifestIcons } from "../shared-web/src/serviceIcons";
import { DRIVE_LOOK } from "../shared-web/src/serviceLooks";

// Leafen Drive's screens are served under /drive/ and /office/ by the server
// (internal/drive), which embeds this build (dist/): its files under
// /drive/assets/, its page for every other address. Sign-in, signed requests
// and languages come from the shared web layer (../shared-web), nothing else
// outside.
// The drive as an app of its own: its web app manifest at
// /drive/manifest.webmanifest, which a browser installs it from in its own
// way, and the Korean one (manifest.ko.webmanifest) that a Korean
// screen names instead (App.tsx); its icons and the tab's are the services'
// shared ones (shared-web serviceIcons.ts, served at /service-icons/).
type AppNames = { name: string; shortName: string };
function installManifest(app: { names: Record<"en" | "ko", AppNames>; start: string; colour: string }): Plugin {
  let base = "/";
  const manifest = (language: "en" | "ko") => JSON.stringify({
    id: base,
    name: app.names[language].name,
    short_name: app.names[language].shortName,
    start_url: app.start,
    scope: base,
    lang: language,
    display: "standalone",
    background_color: app.colour,
    theme_color: app.colour,
    icons: serviceManifestIcons("drive"),
  }, null, 2);
  const mark = () => createHash("sha256").update(manifest("en") + manifest("ko")).digest("hex").slice(0, 10);
  return {
    name: "install-manifest",
    apply: "build",
    configResolved(config) {
      base = config.base;
    },
    transformIndexHtml: () => [
      installedAppTitle(app.names),
      { tag: "link", attrs: { rel: "manifest", href: `${base}manifest.webmanifest?v=${mark()}` }, injectTo: "head" },
      ...serviceFaviconLinks("drive").map((link) => ({ tag: "link", attrs: { ...link }, injectTo: "head" as const })),
    ],
    generateBundle() {
      this.emitFile({ type: "asset", fileName: "manifest.webmanifest", source: manifest("en") });
      this.emitFile({ type: "asset", fileName: "manifest.ko.webmanifest", source: manifest("ko") });
    },
  };
}

// The build's files by name, for the device that keeps the screens to open
// them without the server (drive-web/src/offline/keeping.ts).
const offlineFiles = (): Plugin => ({
  name: "offline-files",
  apply: "build",
  enforce: "post",
  generateBundle: {
    order: "post",
    handler(_, bundle) {
      const files = Object.keys(bundle).filter((name) => /^assets\/|^read\.js$|^manifest(\.ko)?\.webmanifest$/.test(name)).sort();
      this.emitFile({ type: "asset", fileName: "offline-files.json", source: JSON.stringify({ files }) });
    },
  },
});

export default defineConfig({
  base: "/drive/",
  plugins: [
    react(),
    installManifest({
      names: { en: { name: "Leafen Drive", shortName: "Drive" }, ko: { name: "리펜 드라이브", shortName: "드라이브" } },
      start: "/drive/home",
      colour: "#f6f8fc",
    }),
    // Drawn as the person reads from the first, what a link opens with no one signed in light; and its files kept whole
    // in a browser: one that came cut short is fetched anew (shared-web servicePage.mjs).
    servicePage({ look: { ...DRIVE_LOOK, signedOut: "light" }, ground: ["styles-palette.css", "styles.css"].map((name) => resolve(__dirname, "src", name)) }), reportForm(),
    offlineFiles(),
  ],
  resolve: {
    alias: { "@leafen/shared-web": resolve(__dirname, "../shared-web/src") },
    // The shared layer's icons (shared-web/src/icons.tsx) import React and
    // Phosphor from outside this folder: they come from this app's packages,
    // as everything here does, so the screens and the icons draw with one
    // React.
    dedupe: ["react", "@phosphor-icons/react"],
  },
  server: {
    fs: { allow: [searchForWorkspaceRoot(__dirname), resolve(__dirname, "../shared-web")] },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
});
