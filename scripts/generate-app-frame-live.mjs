#!/usr/bin/env node
// An app's page opens its rooms' connections itself, with a WebSocket its own
// code or a library of its makes, and runs no module of Leafen's. Leafen's own
// script puts the screens' live connection (shared-web/src/liveSocket.ts) in
// their place there, for the rooms' addresses alone, so an app goes on where
// a proxy before the server stops WebSockets, whatever SDK it was made with.
// It asks the server where the page's policy lets it already: a page plugin's
// under its own files' folder, an app platform's app's among its rooms.
// This writes it from the screens' files: their types and comments left out,
// one after another in a function of its own.
//
//	node scripts/generate-app-frame-live.mjs --write|--check
import { readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { Script } from "node:vm";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const typescript = createRequire(join(root, "web/package.json"))("typescript");
const target = join(root, "internal/appframe/live.generated.js");
// Each after those it takes from.
const FILES = ["liveLineWire.generated.ts", "liveLine.ts", "liveWay.ts", "liveServer.ts", "liveSocket.ts"];

function plain(name) {
  const source = readFileSync(join(root, "shared-web/src", name), "utf8");
  for (const [, from] of source.matchAll(/^import [^;]*? from "([^"]+)";/gmsu)) {
    const before = FILES.slice(0, FILES.indexOf(name)).map((file) => `./${file.replace(/\.ts$/u, "")}`);
    if (!before.includes(from)) throw new Error(`shared-web/src/${name} imports ${from}: an app's page has only ${FILES.join(", ")}, each after those it takes from`);
  }
  const { outputText } = typescript.transpileModule(source, {
    compilerOptions: { target: "ES2022", module: "ESNext", removeComments: true, useDefineForClassFields: true, newLine: "lf" },
  });
  return outputText.replace(/^import [^;]*;\n/gmu, "").replace(/^export /gmu, "").replace(/^\{\};\n/gmu, "").trim();
}

const text = `// Leafen: an app's rooms go on where a proxy stops WebSockets. Written by scripts/generate-app-frame-live.mjs from shared-web/src/liveSocket.ts.
(() => {
${FILES.map(plain).join("\n")}
const here = new URL(document.currentScript.src).pathname, plugin = here.startsWith("/apps-frame/");
const rooms = plugin ? "/api/leafen/v1/app-rooms/" : "/a/_platform/rooms/";
liveDoor.tried = rooms + liveLineFrameName;
liveDoor.asked = plugin ? here.slice(0, here.lastIndexOf("/") + 1) + liveLineFrameName : liveDoor.tried;
standForWebSockets(new RegExp(\`^\${rooms}\`, "u"));
})();
`;
// Two of the files naming a thing alike would be no script at all.
new Script(text);

if (process.argv[2] === "--write") {
  writeFileSync(target, text);
  console.log(`Wrote ${text.length} characters for the apps' pages.`);
} else if (process.argv[2] === "--check") {
  if (readFileSync(target, "utf8") !== text) {
    throw new Error("internal/appframe/live.generated.js is not what shared-web/src/liveSocket.ts is now; "
      + "run node scripts/generate-app-frame-live.mjs --write");
  }
  console.log("The apps' pages' live connections are the screens'.");
} else {
  throw new Error("usage: node scripts/generate-app-frame-live.mjs --write|--check");
}
