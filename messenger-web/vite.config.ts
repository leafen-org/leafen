import react from "@vitejs/plugin-react";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
import { defineConfig, searchForWorkspaceRoot, type Plugin } from "vite";
import { keptZstd } from "../shared-web/build/keptZstd.mjs";
import { reportForm } from "../shared-web/build/reportForm.mjs";
import { servicePage } from "../shared-web/build/servicePage.mjs";
import { installedAppTitle } from "../shared-web/src/installedApp";
import { serviceFaviconLinks, serviceManifestIcons } from "../shared-web/src/serviceIcons";
import { MESSENGER_LOOK } from "../shared-web/src/serviceLooks";

// The messenger's screens are a web app of their own, served under
// /messenger/ by the same server as the documents. They share only the thin
// layer every app on the server uses (shared-web: signing in, signed-in
// requests, languages, the server's shared faces). In development the dev
// server sends the Web API's calls, and the shared faces at /fonts/leafen/,
// to a local Leafen server (LEAFEN_MESSENGER_API, by default 127.0.0.1:19080);
// a build leaves the faces' addresses as they are, for the server serves them.
// The messenger as an app of its own: its web app manifest at
// /messenger/manifest.webmanifest, which a browser installs it from in its
// own way, and the Korean one (manifest.ko.webmanifest) a Korean
// screen names instead (useAccountLanguage.ts) — named as the phone apps are,
// Leafen Messenger and 리펜 메신저. Its icons and the tab's are the services'
// shared ones (shared-web serviceIcons.ts, served at /service-icons/).
function installManifest(): Plugin {
  const names = { en: { name: "Leafen Messenger", short: "Messenger" }, ko: { name: "리펜 메신저", short: "메신저" } };
  let base = "/";
  const manifest = (language: "en" | "ko") =>
    JSON.stringify(
      {
        name: names[language].name,
        short_name: names[language].short,
        id: base,
        start_url: base,
        scope: base,
        lang: language,
        display: "standalone",
        background_color: "#1a1d21",
        theme_color: "#1a1d21",
        icons: serviceManifestIcons("messenger"),
      },
      null,
      2,
    );
  const mark = () => createHash("sha256").update(manifest("en") + manifest("ko")).digest("hex").slice(0, 10);
  return {
    name: "install-manifest",
    configResolved(config) {
      base = config.base;
    },
    transformIndexHtml: () => [
      installedAppTitle({ en: { shortName: names.en.short }, ko: { shortName: names.ko.short } }),
      { tag: "link", attrs: { rel: "manifest", href: `${base}manifest.webmanifest?v=${mark()}` }, injectTo: "head" },
      ...serviceFaviconLinks("messenger").map((link) => ({ tag: "link", attrs: { ...link }, injectTo: "head" as const })),
    ],
    generateBundle() {
      this.emitFile({ type: "asset", fileName: "manifest.webmanifest", source: manifest("en") });
      this.emitFile({ type: "asset", fileName: "manifest.ko.webmanifest", source: manifest("ko") });
    },
  };
}

export default defineConfig({
  base: "/messenger/",
  plugins: [
    react(),
    installManifest(),
    // Its light or dark and its theme from the first, as this browser keeps them (src/palette.ts).
    servicePage({
      look: MESSENGER_LOOK,
      ground: ["palettes.css", "themes-dark.css", "themes-light.css", "themes.css", "frame.css", "panelCorners.css"].map((name) => resolve(import.meta.dirname, "src", name)),
    }),
    reportForm(),
    // The camera backgrounds' WebAssembly runtime, kept zstd-compressed: 13.8 MB → 2.8 MB in what the server carries.
    keptZstd(),
  ],
  resolve: {
    alias: { "@leafen/shared-web": resolve(import.meta.dirname, "../shared-web/src") },
    // The shared layer's icons (shared-web/src/icons.tsx) import React and
    // Phosphor from outside this folder: they come from this app's packages,
    // as everything here does, so the screens and the icons draw with one
    // React.
    dedupe: ["react", "@phosphor-icons/react"],
  },
  server: {
    port: 19081,
    strictPort: true,
    fs: { allow: [searchForWorkspaceRoot(import.meta.dirname), resolve(import.meta.dirname, "../shared-web")] },
    proxy: {
      "/messenger/api": process.env.LEAFEN_MESSENGER_API ?? "http://127.0.0.1:19080",
      "/fonts/leafen": process.env.LEAFEN_MESSENGER_API ?? "http://127.0.0.1:19080",
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    rolldownOptions: { external: [/^\/fonts\/leafen\//] },
  },
});
