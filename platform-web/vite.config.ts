import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { defineConfig, searchForWorkspaceRoot } from "vite";
import { appFilesAgain } from "../shared-web/build/appFiles.mjs";

// The platform's frame — the page every installed app's address opens
// (internal/platform), which draws the app's screen in a sealed frame and
// carries its calls — is served from /a/_platform/web/, a name no app's
// address can take. Sign-in, signed requests and languages come from the
// shared web layer (../shared-web), nothing else outside.
//
// Its tab shows Leafen's icon by the address the pages give it, marked with
// its picture's bytes as the pages' build marks it
// (web/scripts/app-icon-addresses.mjs): a browser that kept another picture
// for the bare /favicon.ico asks again, and the frame doesn't go on showing
// an icon Leafen has changed since. The picture is the pages' own
// (web/public), read here, not imported.
const favicon = `/favicon.ico?v=${createHash("sha256").update(readFileSync(resolve(__dirname, "../web/public/favicon.ico"))).digest("hex").slice(0, 10)}`;

export default defineConfig({
  base: "/a/_platform/web/",
  resolve: { alias: { "@leafen/shared-web": resolve(__dirname, "../shared-web/src") } },
  server: { fs: { allow: [searchForWorkspaceRoot(__dirname), resolve(__dirname, "../shared-web")] } },
  build: { outDir: "dist", emptyOutDir: true },
  plugins: [{
    name: "leafen-platform-icon",
    transformIndexHtml: (html) => html.replace("<!-- leafen icon -->", `<link rel="icon" href="${favicon}" />`),
  },
  // Its files kept whole in a browser: one that came cut short is fetched anew
  // (shared-web appFiles.ts). The frame drew once #place holds more than the
  // line it waits with, still empty: its first words, or the app's screen.
  appFilesAgain({ drawn: "#place > :not(#note:empty)" })],
});
