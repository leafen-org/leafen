import react from "@vitejs/plugin-react";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
import { defineConfig, searchForWorkspaceRoot, type Plugin } from "vite";
import { reportForm } from "../shared-web/build/reportForm.mjs";
import { servicePage } from "../shared-web/build/servicePage.mjs";
import { installedAppTitle } from "../shared-web/src/installedApp";
import { serviceFaviconLinks, serviceManifestIcons } from "../shared-web/src/serviceIcons";
import { DRIVE_LOOK } from "../shared-web/src/serviceLooks";

// Leafen Drive's office screens — the Word, Excel and PowerPoint editors' pages —
// are served under /office/ by the server (internal/drive), which embeds this
// build (dist/): its files under /office/assets/, its page for an editor's
// address. They are an app of their own, apart from the drive's screens, so a
// phone app that carries the office carries no drive. Sign-in, signed
// requests and languages come from the shared web layer (../shared-web); the
// engines come from the server's Office Editor package at run time.
// The screens' install picture: a web app manifest, made at build, in English
// and in Korean (main.tsx names the Korean one for a Korean screen), with the
// office's icon from Leafen's one set of service icons (shared-web
// serviceIcons, served under /service-icons/), as are the tab's icons; the
// page names the manifest by its own bytes (?v=), so a changed one is an
// address a browser hasn't seen and asks for.
function installManifest(app: { start: string; colour: string; names: Record<"en" | "ko", { name: string; shortName: string }> }): Plugin {
  const mark = (bytes: string) => createHash("sha256").update(bytes).digest("hex").slice(0, 10);
  let base = "/";
  const manifests: Record<string, string> = {};
  return {
    name: "install-manifest",
    apply: "build",
    configResolved(config) {
      base = config.base;
      for (const [lang, { name, shortName }] of Object.entries(app.names)) {
        manifests[lang === "en" ? "manifest.webmanifest" : `manifest.${lang}.webmanifest`] = JSON.stringify({
          id: base, name, short_name: shortName, lang, start_url: app.start, scope: base, display: "standalone",
          background_color: app.colour, theme_color: app.colour, icons: serviceManifestIcons("office"),
        }, null, 2);
      }
    },
    transformIndexHtml: () => [
      installedAppTitle(app.names),
      { tag: "link", attrs: { rel: "manifest", href: `${base}manifest.webmanifest?v=${mark(Object.values(manifests).join(""))}` }, injectTo: "head" },
      ...serviceFaviconLinks("office").map((attrs) => ({ tag: "link", attrs, injectTo: "head" as const })),
    ],
    generateBundle() {
      for (const [fileName, source] of Object.entries(manifests)) this.emitFile({ type: "asset", fileName, source });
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
      const files = Object.keys(bundle).filter((name) => /^assets\/|^read\.js$|^manifest(\.\w+)?\.webmanifest$/.test(name)).concat("hangul-frame.js").sort();
      this.emitFile({ type: "asset", fileName: "offline-files.json", source: JSON.stringify({ files }) });
    },
  },
});

// The module that begins opening the file an editor's address names (src/begin.ts) is the page's first script, asked
// for first and run as soon as it has come, before the rest of the page's code has; a module the rest shares with it
// runs once.
const beginFirst = (): Plugin => {
  let base = "/";
  return {
    name: "begin-first",
    apply: "build",
    configResolved(config) {
      base = config.base;
    },
    transformIndexHtml: {
      order: "post",
      handler(_, context) {
        const first = Object.values(context.bundle ?? {}).find((file) => file.type === "chunk" && file.isEntry && file.name === "begin");
        return first ? [{ tag: "script", attrs: { type: "module", crossorigin: true, async: true, src: `${base}${first.fileName}` }, injectTo: "head-prepend" }] : [];
      },
    },
  };
};

export default defineConfig({
  base: "/office/",
  plugins: [
    react(),
    installManifest({
      start: "/office/document",
      colour: "#f6f8fc",
      names: { en: { name: "Leafen Office", shortName: "Office" }, ko: { name: "리펜 오피스", shortName: "오피스" } },
    }),
    offlineFiles(),
    // Drawn as the person reads from the first; a file published to the web is light whoever reads it (src/appearance.ts).
    servicePage({ look: { ...DRIVE_LOOK, lightAt: "^/office/p/" }, ground: ["styles-palette.css", "styles.css"].map((name) => resolve(__dirname, "src", name)) }), reportForm(),
    beginFirst(),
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
    // The reading module is an entry of its own at a name that stays —
    // /office/read.js, kept as the page is (not as a hashed asset) — which
    // the drive's preview draws with too; and the module that begins opening
    // a file, the page's first script (beginFirst).
    rollupOptions: {
      input: { index: resolve(__dirname, "index.html"), read: resolve(__dirname, "src/read.ts"), begin: resolve(__dirname, "src/begin.ts") },
      preserveEntrySignatures: "exports-only",
      output: { entryFileNames: (chunk) => (chunk.name === "read" ? "read.js" : "assets/[name]-[hash].js") },
    },
  },
});
