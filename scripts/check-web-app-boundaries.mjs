#!/usr/bin/env node
// The documents' screens (web/), the messenger's (messenger-web/ in its
// repository), the drive's (drive-web/ in its), the office editors'
// (office-web/ in the office's) and the app platform's frame
// (platform-web/) are web apps of their own, each with its
// own design: none imports another's code, so none drifts toward another's
// look. What they truly share — a
// thin layer for calling the server as the person signed in, the sign-in
// itself, its generated wire types, which language a person reads, how a text
// file's letters are read and Leafen's one set of icons for the services'
// screens — lives in the shared folders listed in `shared` below (shared-web/).
//
// Reading only the source, it fails when a file of one app imports a path
// inside another app's folder, when a service's screens import anything
// outside their own folder and the shared ones — the documents' screens keep
// their older imports of the server's own files — and when a shared file
// imports anything but the shared folders' files and the packages in
// `sharedPackages` (what the builds run in node, shared-web/build, node's
// own modules too, and no screen imports it): no app's code, and no other
// package, since each app builds the shared files with its own packages: an
// app that takes a shared
// file — itself or through another — depends on the packages that file
// imports, or it fails. A service's screens draw their icons from the shared
// set only, so importing Phosphor themselves fails, and every app that has
// Phosphor locks it at one release, the documents' too, or it fails.
// It fails too when the screens' list of the paths kept for the services
// beside the documents is not the server's, when the screens read the words
// under the pages' own /pages/ otherwise than the server or open at a word of
// the root's an installed app could be given, when a service
// keeps something on the device that the shared list of it doesn't name, and
// when an app's screens reach the clipboard themselves rather than the
// shared one way (shared-web/src/copyText.ts, copyParts.ts), or the
// browser's crypto a plain http address on the network has none of rather
// than the shared one place that does without
// (shared-web/src/browserCrypto.ts), and when they open a live connection
// themselves rather than the shared one that goes on where a proxy stops
// WebSockets (shared-web/src/liveSocket.ts), and when a window over an app's screen
// is drawn elsewhere than where its presses, the whole screen and the focus
// are kept the person's (platform-web/src/appWindow.ts,
// web/src/lib/overlayLayer.ts), and when an app's first file doesn't keep
// what is typed where it is written (shared-web/src/typingKept.ts), and when
// a service's doesn't have its screens under a finger as every one's are
// (shared-web/src/fingerTaps.ts), and when a list to pick one from is written
// on its own rather than with the shared one, whose arrow is the service's
// and the same in every browser (shared-web/src/listPick.tsx), and when a
// write of an app's screens goes with no name for its sending, which a
// browser may send twice (named-sendings.mjs):
//
//	node scripts/check-web-app-boundaries.mjs
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, extname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { appRepositories, serviceScreens } from "./app-repositories.mjs";
import { unnamedSendings } from "./named-sendings.mjs";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");

// shared are folders every app may import from.
const shared = ["shared-web"];

// apps are the web apps whose code stays apart, by folder: the documents'
// and every service's, <service>-web with a package of its own beside it or
// at the top of an app's repository, so a service added later is held to all
// of this from its first file.
const apps = ["web", ...["", ...appRepositories.map(({ folder }) => `${folder}/`)]
  .flatMap((top) => readdirSync(join(root, top)).filter((name) => name.endsWith("-web")).map((name) => top + name))
  .filter((folder) => !shared.includes(folder) && statSync(join(root, folder, "package.json"), { throwIfNoEntry: false }))
  .sort()];
const unseen = serviceScreens.filter((folder) => !apps.includes(folder));
if (unseen.length > 0) throw new Error(`${unseen.join(", ")} isn't among the web apps this check reads`);

// closed are the apps that import nothing but their own folder and the
// shared ones: every service's.
const closed = new Set(apps.filter((app) => app !== "web"));

// sharedPackages are the packages a shared file may import — the icons'
// (shared-web/src/icons.tsx and the files it names). Every app builds the
// shared files it takes with its own packages (each service's
// vite.config.ts takes them from its own folder), so a package is a
// dependency of every app whose files reach it:
// the platform's frame, which draws no icon, has neither.
const sharedPackages = ["react", "@phosphor-icons/react"];

// iconPackages are drawn by the services' screens only through the shared
// set, and are one release in every app that has them, the documents'
// included, so an icon is the same drawing wherever it stands.
const iconPackages = new Set(["@phosphor-icons/react"]);

// packageOf is the package a bare import names: "react" for
// "react/jsx-runtime", "@scope/name" for "@scope/name/sub".
const packageOf = (specifier) => specifier.split("/").slice(0, specifier.startsWith("@") ? 2 : 1).join("/");

const sourceExtensions = new Set([".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"]);
const skipped = new Set(["node_modules", "dist", ".vite"]);

function* sources(folder) {
  let entries;
  try {
    entries = readdirSync(folder);
  } catch {
    return;
  }
  for (const name of entries) {
    if (skipped.has(name)) continue;
    const path = join(folder, name);
    const stat = statSync(path);
    if (stat.isDirectory()) yield* sources(path);
    else if (sourceExtensions.has(extname(name))) yield path;
  }
}

// importPattern finds the paths a file imports: static and dynamic imports,
// re-exports and requires.
const importPattern = /(?:\bimport\s*(?:[^'"()]*?\bfrom\s*)?|\bexport\s*[^'"()]*?\bfrom\s*|\bimport\s*\(\s*|\brequire\s*\(\s*)["']([^"']+)["']/g;

function appOf(path) {
  const inside = relative(root, path).split(sep).join("/");
  return apps.find((app) => inside === app || inside.startsWith(`${app}/`)) ?? null;
}

const inSharedFolder = (path) => shared.some((folder) => path.startsWith(join(root, folder) + sep));

// What the apps' builds run in node (their vite configurations, the
// documents' build scripts) — shared-web/build — may take node's own modules
// too, and no screen takes it: it is never in a page.
const buildFolder = join(root, "shared-web", "build") + sep;

// sharedFile is the shared file an import names, by its path or by the name
// the services' configurations give the shared folder; null for any other.
const sharedName = "@leafen/shared-web/";
function sharedFile(file, specifier) {
  const path = specifier.startsWith(sharedName) ? join(root, "shared-web/src", specifier.slice(sharedName.length))
    : specifier.startsWith(".") ? resolve(dirname(file), specifier) : null;
  if (!path || !inSharedFolder(path)) return null;
  return ["", ...sourceExtensions].map((extension) => path + extension).find((each) => statSync(each, { throwIfNoEntry: false })?.isFile()) ?? null;
}

// What each shared file takes: other shared files and packages.
const sharedImports = new Map();
// The shared files each app's own files import.
const takenShared = new Map(apps.map((app) => [app, new Set()]));

const problems = [];
for (const folder of shared) {
  for (const file of sources(join(root, folder))) {
    const text = readFileSync(file, "utf8");
    const taken = { files: [], packages: [] };
    sharedImports.set(file, taken);
    for (const match of text.matchAll(importPattern)) {
      const specifier = match[1];
      const relativeTarget = specifier.startsWith(".") || specifier.startsWith("/");
      const named = sharedFile(file, specifier);
      if (named) taken.files.push(named);
      if (specifier.startsWith("node:") && file.startsWith(buildFolder)) continue;
      if (!relativeTarget && sharedPackages.includes(packageOf(specifier))) {
        taken.packages.push(packageOf(specifier));
        continue;
      }
      if (!relativeTarget || !inSharedFolder(resolve(dirname(file), specifier))) {
        problems.push(`${relative(root, file)} imports ${specifier}, outside the shared folders`);
      }
    }
  }
}
for (const app of apps) {
  for (const file of sources(join(root, app))) {
    const text = readFileSync(file, "utf8");
    for (const match of text.matchAll(importPattern)) {
      const specifier = match[1];
      const named = sharedFile(file, specifier);
      if (named) takenShared.get(app).add(named);
      if (named?.startsWith(buildFolder) && relative(join(root, app), file).split(sep)[0] === "src") {
        problems.push(`${relative(root, file)} imports ${specifier}, which the build runs in node, never a page`);
      }
      if (!specifier.startsWith(".") && !specifier.startsWith("/")) {
        if (closed.has(app) && iconPackages.has(packageOf(specifier))) {
          problems.push(`${relative(root, file)} imports ${specifier}: a service's screens draw icons from the shared set (shared-web/src/icons.tsx)`);
        }
        continue;
      }
      const target = resolve(dirname(file), specifier);
      const targetApp = appOf(target);
      if (targetApp && targetApp !== app) {
        problems.push(`${relative(root, file)} imports ${specifier}, which is ${targetApp}'s`);
        continue;
      }
      if (closed.has(app) && !inSharedFolder(target) && !target.startsWith(join(root, app) + sep)) {
        problems.push(`${relative(root, file)} imports ${specifier}, outside ${app} and the shared folders`);
      }
    }
  }
}

// packagesThrough are the packages an app's shared files import, those the
// shared files it takes take themselves included.
function packagesThrough(app) {
  const seen = new Set();
  const packages = new Set();
  const waiting = [...takenShared.get(app)];
  while (waiting.length > 0) {
    const file = waiting.pop();
    if (seen.has(file)) continue;
    seen.add(file);
    const taken = sharedImports.get(file);
    if (!taken) continue;
    waiting.push(...taken.files);
    for (const name of taken.packages) packages.add(name);
  }
  return packages;
}
const needed = new Map(apps.map((app) => [app, packagesThrough(app)]));

// The packages the shared files an app takes import are that app's; the
// icons' at one release in every app that has them.
for (const name of sharedPackages) {
  const versions = new Map();
  for (const app of apps) {
    const declared = JSON.parse(readFileSync(join(root, app, "package.json"), "utf8")).dependencies?.[name];
    const locked = JSON.parse(readFileSync(join(root, app, "package-lock.json"), "utf8")).packages?.[`node_modules/${name}`]?.version;
    if (declared && locked) versions.set(app, locked);
    else if (needed.get(app).has(name)) problems.push(`${app} does not depend on ${name}, which the shared files it takes import`);
  }
  if (iconPackages.has(name) && new Set(versions.values()).size > 1) {
    problems.push(`the apps lock ${name} at different versions (${[...versions].map(([app, version]) => `${app} ${version}`).join(", ")}): one icon would be two drawings`);
  }
}

// The paths kept for the services beside the documents are the server's
// list (servicePrefixes in internal/app/service_routes.go). Every app reads
// it from the shared sign-in side (shared-web/src/commonSignIn.ts) and the
// documents' service worker, a file of its own that imports nothing, keeps a
// copy: both must be the same list.
const listIn = (file, pattern) => {
  const found = readFileSync(join(root, file), "utf8").match(pattern);
  if (!found) {
    problems.push(`${file} no longer holds the paths kept for the services`);
    return null;
  }
  return [...found[1].matchAll(/"([^"]*)"/g)].map((match) => match[1]).join(" ");
};
const servicePaths = listIn("internal/app/service_routes.go", /\bservicePrefixes = \[\]string\{([^}]*)\}/);
for (const [file, pattern] of [
  ["shared-web/src/commonSignIn.ts", /\bexport const SERVICE_PATHS = \[([^\]]*)\]/],
  ["web/public/sw.js", /\bconst SERVICE_PATHS = \[([^\]]*)\]/],
]) {
  const copy = listIn(file, pattern);
  if (servicePaths !== null && copy !== null && copy !== servicePaths) {
    problems.push(`${file} keeps the paths ${copy} for the services, but the server keeps ${servicePaths}`);
  }
}

// The folders the documents' service worker leaves to the server are the
// ones the server alone answers in, a missing path there 404 rather than
// the app's page (serverOnlyFolders in internal/app/web_app_route.go): one
// list, the worker's with each folder's last slash.
const serverFolders = readFileSync(join(root, "internal/app/web_app_route.go"), "utf8").match(/\bserverOnlyFolders = \[\]string\{([^}]*)\}/);
const workerFolders = readFileSync(join(root, "web/public/sw.js"), "utf8").match(/\bconst SERVER_PAGE_PREFIXES = \[([^\]]*)\]/);
if (!serverFolders || !workerFolders) {
  problems.push("internal/app/web_app_route.go or web/public/sw.js no longer holds the folders only the server answers in");
} else {
  const quoted = (found) => [...found[1].matchAll(/"([^"]*)"/g)].map((match) => match[1]);
  const server = quoted(serverFolders).map((folder) => `${folder}/`).join(" ");
  const worker = quoted(workerFolders).join(" ");
  if (server !== worker) {
    problems.push(`web/public/sw.js leaves ${worker} to the server, but the server answers alone in ${server}`);
  }
}

// The words the screens open something at right under the server's address are
// all in the server's list of them (screenRootNames in internal/app/
// root_names.go), so that no installed app is given one as its short address.
// They are read in the files that say what an address opens.
const rootNames = readFileSync(join(root, "internal/app/root_names.go"), "utf8").match(/\bscreenRootNames = \[\]string\{([^}]*)\}/);
if (!rootNames) {
  problems.push("internal/app/root_names.go no longer holds the words the screens open at");
} else {
  const held = new Set([...rootNames[1].matchAll(/"([^"]*)"/g)].map((match) => match[1]));
  for (const file of ["web/src/App.tsx", "web/src/lib/router.ts", "web/src/lib/pagesEntrance.ts", "web/src/lib/workspaceHomeAddress.ts",
    "web/src/lib/publicLinkPaths.ts", "web/src/lib/remoteSignOut.ts", "web/src/lib/switcherLists.ts", "web/src/components/auth/initialAuthEntry.ts",
    "web/src/components/auth/authGateStart.ts", "web/src/components/serverAdmin/serverAdminModel.ts"]) {
    const words = [...readFileSync(join(root, file), "utf8").matchAll(
      /(?:pathname === "|pathname\.startsWith\("|_PATH = "|prefix: "|\/\^\\)\/([a-z][a-z-]*)/g)].map((match) => match[1]);
    if (words.length === 0) problems.push(`${file} no longer says what an address opens: scripts/check-web-app-boundaries.mjs reads the root's words there`);
    for (const word of new Set(words)) {
      if (!held.has(word)) problems.push(`${file} opens /${word}, which internal/app/root_names.go doesn't hold (screenRootNames): an app could be given it as its short address`);
    }
  }
}

// The words right under the pages' own /pages/ that are no page's ID are the
// server's (internal/app/pages_address_space.go), the screens'
// (web/src/lib/pagesAddressSpace.mjs) and the app platform's frame's, which
// opens a page an app names (platform-web/src/pagesWords.ts), alike: one
// reading of an address there.
for (const [name, goName, jsName] of [["places", "pagesPlaces", "PAGES_PLACES"], ["held words", "pagesHeldWords", "PAGES_HELD_WORDS"]]) {
  const server = readFileSync(join(root, "internal/app/pages_address_space.go"), "utf8").match(new RegExp(`\\b${goName} = \\[\\]string\\{([^}]*)\\}`));
  const screens = readFileSync(join(root, "web/src/lib/pagesAddressSpace.mjs"), "utf8").match(new RegExp(`\\bexport const ${jsName} = \\[([^\\]]*)\\]`));
  const frame = readFileSync(join(root, "platform-web/src/pagesWords.ts"), "utf8").match(new RegExp(`\\bexport const ${jsName} = \\[([^\\]]*)\\]`));
  if (!server || !screens || !frame) {
    problems.push(`internal/app/pages_address_space.go, web/src/lib/pagesAddressSpace.mjs or platform-web/src/pagesWords.ts no longer holds the pages' ${name}`);
    continue;
  }
  const quoted = (found) => [...found[1].matchAll(/"([^"]*)"/g)].map((match) => match[1]).join(" ");
  if (quoted(server) !== quoted(screens)) {
    problems.push(`the screens read the pages' ${name} under /pages/ as ${quoted(screens)}, but the server as ${quoted(server)}`);
  }
  if (quoted(server) !== quoted(frame)) {
    problems.push(`the app platform's frame reads the pages' ${name} under /pages/ as ${quoted(frame)}, but the server as ${quoted(server)}`);
  }
}

// What a service keeps on a person's device for when the server doesn't
// answer goes as their sign-in ends by the shared list of it
// (shared-web/src/keptByServices.ts), which names the caches and where in
// them it lies, and what a person wrote by its name (shared-web/src/
// writtenHere.ts): every cache or writing a service names
// leafen-<service>-offline-<what> is there, at the folder that service's own
// code keeps a cache under.
const keptList = ["shared-web/src/keptByServices.ts", "shared-web/src/writtenHere.ts"].map((file) => readFileSync(join(root, file), "utf8")).join("\n");
const keptFolders = new Map([...keptList.matchAll(/\bholds: "([^"]+)",[^}]*?\blist: "([^"]+\/)[^"/]*"/g)].map((match) => [match[1], match[2]]));
if (keptFolders.size === 0) problems.push("shared-web/src/keptByServices.ts no longer lists what the services keep on a device");
for (const app of closed) {
  for (const file of sources(join(root, app))) {
    const text = readFileSync(file, "utf8");
    for (const [, name] of text.matchAll(/["'`](leafen-[a-z]+-offline-[a-z]+)["'`]/g)) {
      if (!keptList.includes(`"${name}"`)) {
        problems.push(`${relative(root, file)} keeps ${name} on the device, which shared-web/src/keptByServices.ts doesn't name: it would stay once its person signs out`);
      }
      const folder = keptFolders.get(name);
      if (folder && !text.includes(`"${folder}"`)) {
        problems.push(`${relative(root, file)} keeps ${name} elsewhere than ${folder}, where shared-web/src/keptByServices.ts looks for it`);
      }
    }
  }
}

// Every app's screens copy and read the clipboard the one way every app
// shares (shared-web/src/copyText.ts for a text, copyParts.ts for a picture,
// rich text or a part still being made), never the browser's clipboard
// itself: a screen that called it copied nothing over plain http on the
// local network, where it is missing, and said nothing of it. A paste or copy
// event's own clipboard data is the event's, and stays the screen's to read.
// The documents' editor keeps its own way for what it copies of a page
// (web/src/lib/clipboard.ts): its copy event carries Leafen's own types
// beside the text and HTML, which the shared way's doesn't.
const ownClipboard = /\bnavigator\s*\.\s*clipboard\b|\bexecCommand\s*\(\s*["'`]copy["'`]/;
const ownClipboardWays = new Set(["web/src/lib/clipboard.ts"]);
for (const app of apps) {
  for (const file of sources(join(root, app))) {
    if (ownClipboardWays.has(relative(root, file).split(sep).join("/"))) continue;
    const lines = readFileSync(file, "utf8").split("\n");
    lines.forEach((line, index) => {
      if (ownClipboard.test(line) && !/^\s*(\/\/|\*|\/\*)/.test(line)) {
        problems.push(`${relative(root, file)}:${index + 1} reaches the browser's clipboard itself: copy with shared-web/src/copyText.ts, a picture or rich text with copyParts.ts`);
      }
    });
  }
}

// Every app's screens take IDs and hashes from the shared place that knows
// whether the browser gives any (shared-web/src/browserCrypto.ts), never from
// crypto.randomUUID or crypto.subtle themselves: a browser has neither at a
// plain http address on the network, and a screen that called one there as its
// files were read drew nothing at all. A service worker runs only where a
// browser has them, and imports nothing.
const ownCrypto = /\bcrypto\s*(?:\?\.|\.)\s*(?:randomUUID|subtle)\b|\b(?:randomUUID|subtle)\b[^{}]*\}\s*=\s*(?:(?:globalThis|window|self)\s*\.\s*)?crypto\b/;
const cryptoPlace = join(root, "shared-web/src/browserCrypto.ts");
const serviceWorker = /^public\/sw[^/]*\.js$/;
for (const folder of [...apps, ...shared]) {
  for (const file of sources(join(root, folder))) {
    if (file === cryptoPlace || serviceWorker.test(relative(join(root, folder), file).split(sep).join("/"))) continue;
    readFileSync(file, "utf8").split("\n").forEach((line, index) => {
      if (ownCrypto.test(line) && !/^\s*(\/\/|\*|\/\*)/.test(line)) {
        problems.push(`${relative(root, file)}:${index + 1} reaches the browser's crypto itself, which a plain http address lacks: take IDs and hashes from shared-web/src/browserCrypto.ts`);
      }
    });
  }
}

// Every live connection of the screens opens the shared way
// (shared-web/src/liveSocket.ts), a WebSocket which goes by plain requests
// where a proxy before the server stops those: a screen that opened the
// browser's own there would never hear its server. A library that opens its
// own is had to open that one too (standForWebSockets), as LiveKit is.
const ownSocket = /\bnew\s+(?:(?:globalThis|window|self)\s*\.\s*)?(?:WebSocket|EventSource|WebTransport)\s*\(|\bnew\s+WebsocketProvider\s*\(/;
const sharedSocket = /\bWebSocketPolyfill:\s*LiveSocket\b/;
for (const folder of [...apps, ...shared]) {
  for (const file of sources(join(root, folder))) {
    const lines = readFileSync(file, "utf8").split("\n");
    lines.forEach((line, index) => {
      // y-websocket opens the class it is given: named within the call, whose lines follow.
      if (!ownSocket.test(line) || /^\s*(\/\/|\*|\/\*)/.test(line) || sharedSocket.test(lines.slice(index, index + 8).join("\n"))) return;
      problems.push(`${relative(root, file)}:${index + 1} opens a live connection of its own, which a proxy may stop: open shared-web/src/liveSocket.ts's LiveSocket (a WebsocketProvider's WebSocketPolyfill)`);
    });
  }
}

// A list to pick one from is the shared one (shared-web/src/listPick.tsx): the
// browser's own keeps its keys and what a screen reader says of it, with the
// service's mark in place of an arrow that is another in every browser. One
// written on its own wears that arrow.
const ownList = /<select(?![\w-])|\bcreateElement\s*\(\s*["'`]select["'`]/;
const listPlace = join(root, "shared-web/src/listPick.tsx");
for (const folder of [...apps, ...shared]) {
  for (const file of sources(join(root, folder))) {
    if (file === listPlace) continue;
    readFileSync(file, "utf8").split("\n").forEach((line, index) => {
      if (ownList.test(line) && !/^\s*(\/\/|\*|\/\*)/.test(line)) {
        problems.push(`${relative(root, file)}:${index + 1} writes a list to pick from itself, with the browser's arrow: use shared-web/src/listPick.tsx, by the service's own ListPick`);
      }
    });
  }
}

// A window drawn over an app's screen is its person's alone to answer
// (shared-web/src/pressGuard.ts). The app platform's page draws each in one
// place, which sees to it, and the documents draw theirs on their shared
// layer, which does: one drawn as the browser's own dialog elsewhere would
// answer a press meant for the app.
const ownWindow = /\.\s*showModal\s*\(|\bcreateElement\s*\(\s*["'`]dialog["'`]|["'`]?\brole["'`]?\s*[,:=]\s*["'`](?:alert)?dialog["'`]|\baria-modal\b/;
const ownWindows = { "platform-web": { pattern: ownWindow, place: "platform-web/src/appWindow.ts" }, web: { pattern: /\.\s*showModal\s*\(/, place: "web/src/lib/overlayLayer.ts" } };
for (const [app, { pattern, place }] of Object.entries(ownWindows)) {
  for (const file of sources(join(root, app))) {
    if (relative(root, file).split(sep).join("/") === place) continue;
    readFileSync(file, "utf8").split("\n").forEach((line, index) => {
      if (pattern.test(line) && !/^\s*(\/\/|\*|\/\*)/.test(line)) {
        problems.push(`${relative(root, file)}:${index + 1} draws a window itself, where a press meant for an app's screen could answer it: draw it with ${place}`);
      }
    });
  }
}

// What the person types goes where they write, in every service's screens: a
// frame drawn in them that takes the focus has it taken back
// (shared-web/src/typingKept.ts), as each one's first file starts it. The app
// platform's page has nothing to write in but its windows, which keep their
// keys themselves.
for (const app of apps.filter((name) => name !== "platform-web")) {
  const first = join(root, app, "src/main.tsx");
  if (!/^import "[^"]*\/typingKept";$/m.test(readFileSync(first, "utf8"))) {
    problems.push(`${relative(root, first)} doesn't start shared-web/src/typingKept.ts: a frame drawn in its screens could take what is typed beside it`);
  }
}

// A tap presses at once and shows what a pointer's resting would, and an
// iPhone's page keeps its size, on every service's screens
// (shared-web/src/fingerTaps.ts), whose builds go by its mark
// (servicePage.mjs). The documents have their own rules for a touch screen
// (web/src/lib/screenKind.ts, iosViewport.ts).
for (const app of apps.filter((name) => name !== "web")) {
  const first = ["src/main.tsx", "src/main.ts"].map((name) => join(root, app, name)).find((path) => existsSync(path));
  if (!/^import "[^"]*\/fingerTaps";$/m.test(readFileSync(first, "utf8"))) {
    problems.push(`${relative(root, first)} doesn't start shared-web/src/fingerTaps.ts: a finger's tap would show nothing a pointer's resting does, and an iPhone would grow the page at a field`);
  }
}

problems.push(...unnamedSendings(root, [...shared, ...apps].map((folder) => join(root, folder)), sources));

if (problems.length > 0) {
  console.error("check-web-app-boundaries: the web apps don't keep apart:");
  for (const problem of problems) console.error("  " + problem);
  process.exit(1);
}
console.log(`check-web-app-boundaries: ${apps.join(", ")} keep apart, sharing ${shared.join(" and ")}, and leave ${servicePaths} to the services`);
