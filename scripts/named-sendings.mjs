// A browser sends a write again by itself when the connection it kept open
// ends with no answer, so every write of an app's screens names its sending
// and the server does it once (shared-web/src/signedInRequests.ts
// nameSending, internal/app/sends_answered_once.go). What goes the shared
// way (fetchSignedIn, the pages' own transport) is named there. This finds
// the writes that reach the network past it: a fetch given a method other
// than GET, or a request the reading can't tell, neither named itself
// (namedSending) nor in `sendsItself` with why it needs no name. So a new
// one fails the build until it is named or its reason is written down.
//
// check-web-app-boundaries.mjs, which every app's build runs, asks it.
import { readFileSync } from "node:fs";
import { relative, sep } from "node:path";

// sendsItself are the files whose own writes go without a name, or are named
// by what they are given, and why that makes nothing twice. The services'
// are named with their app's folder.
const sendsItself = {
  "shared-web/src/signedInRequests.ts": "names every write it sends",
  "web/src/apiTransport.ts": "names every write it sends (signRequest)",
  "web/src/lib/bodyBytesSent.ts": "sends what the pages' transport named",
  "web/src/lib/liveLeafenArchiveTransferService.ts": "reads an archive's bytes",
  "web/src/authenticatedBinaryResponse.ts": "reads files and documents, by the POSTs it sends too",
  "web/src/components/apps/GuestAppView.tsx": "opens a guest's visit, who has nothing yet to be told by; what they send in it is named",
  "web/src/lib/serverAccounts.ts": "keeps an order and ends a sign-in, the same done twice",
  "web/src/lib/addressProof.ts": "asks a server for its proof, which makes nothing",
  "web/src/lib/agentCodeSignIn.ts": "a code signs in once",
  "shared-web/src/signInsEnding.ts": "ends sign-ins, the same done twice",
  "shared-web/src/signInsHeld.ts": "ends a sign-in, the same done twice",
  "shared-web/src/signInsNotKept.ts": "ends a sign-in, the same done twice",
  "shared-web/src/offlineMade.ts": "the device's own store, through its worker",
  "shared-web/src/engineFiles.ts": "reads the engines' files",
  "shared-web/src/liveLine.ts": "a line's frames are numbered, and one sent again is taken once",
  "shared-web/src/tabAhead.ts": "says where one waiting tab goes, the same done twice",
  "platform-web/src/sends.ts": "a file's piece, which says where in the file it goes",
  "platform-web/src/uploads.ts": "lets go of an upload, the same done twice",
  "platform-web/src/guest.ts": "opens a guest's visit, who has nothing yet to be told by, or an outside address; what they send in it is named",
  "messenger-web/src/useAttachments.tsx": "a file's bytes to the one address made for them",
  "drive-web/src/upload.ts": "a file's piece, which says where in the file it goes",
  "drive-web/src/offline/changes.ts": "the device's own store, through its worker",
  "office-web/src/offline.ts": "the device's own store, through its worker",
  "office-web/src/wopi.ts": "a file's lock, taken or let go by its own ID, and its save, by the save's own name",
  "public/sw-saves.js": "a save as its page named it, and the last words of a page left, the same done twice",
  "public/sw.js": "reads the app's files",
};

const sends = /(?<![\w$])(?:(?:globalThis|window|self)\.)?fetch\(|(?<![\w$])new XMLHttpRequest\b|\.sendBeacon\(/gu;

/** argumentsAt are a call's arguments as written, from its "(" on, split at the commas between them. */
function argumentsAt(text, open) {
  const given = [];
  let depth = 0, from = open + 1, quote = "";
  for (let at = open; at < text.length; at += 1) {
    const letter = text[at];
    if (quote) {
      if (letter === "\\") at += 1;
      else if (letter === quote) quote = "";
      continue;
    }
    if (letter === '"' || letter === "'" || letter === "`") quote = letter;
    else if ("([{".includes(letter)) depth += 1;
    else if (")]}".includes(letter)) {
      depth -= 1;
      if (depth === 0) return [...given, text.slice(from, at).trim()].filter(Boolean);
    } else if (letter === "," && depth === 1) {
      given.push(text.slice(from, at).trim());
      from = at + 1;
    }
  }
  return given;
}

/** needsAName is whether a fetch may write without its sending named, by its second argument. */
function needsAName(text, init) {
  if (!init) return false;
  if (init.startsWith("namedSending(")) return false;
  // One kept first, so it goes again under the same name.
  if (/^[\w$]+$/u.test(init)) return !new RegExp(`\\bconst ${init.replaceAll("$", "\\$")} = namedSending\\(`, "u").test(text);
  const methods = [...init.matchAll(/\bmethod\s*:\s*("[A-Z]+"|[^,}\n]+)/gu)].map((match) => match[1]);
  if (methods.some((method) => method !== '"GET"' && method !== '"HEAD"')) return true;
  // Fields of another's, whose method this reading doesn't know.
  return methods.length === 0 && (/^\{\s*(?:.*,\s*)?method\s*[,}]/su.test(init) || /\.\.\.(?:init|asked|options)\b/u.test(init));
}

/** unnamedSendings are the writes past the shared way that say neither a name nor a reason, as problems to fix. */
export function unnamedSendings(root, folders, sources) {
  const problems = [];
  for (const file of folders.flatMap((folder) => [...sources(folder)])) {
    const path = relative(root, file).split(sep).join("/");
    if (/\.generated\.\w+$|(?:^|\/)scripts\/|\.config\.\w+$|\/build\//u.test(path)) continue;
    const reason = Object.keys(sendsItself).some((each) => path === each || path.endsWith(`/${each}`));
    const text = readFileSync(file, "utf8");
    for (const match of text.matchAll(sends)) {
      const lineStart = text.lastIndexOf("\n", match.index) + 1;
      if (/^\s*(?:\/\/|\*|\/\*)/u.test(text.slice(lineStart, match.index + 1)) || text.slice(lineStart, match.index).includes("// ")) continue;
      if (match[0].endsWith("fetch(") && !needsAName(text, argumentsAt(text, match.index + match[0].length - 1)[1])) continue;
      if (!reason) {
        problems.push(`${path}:${text.slice(0, match.index).split("\n").length} may write without its sending named: send it by fetchSignedIn, `
          + "give fetch namedSending({ … }) (shared-web/src/signedInRequests.ts), or say in scripts/named-sendings.mjs why done twice it makes nothing twice");
      }
    }
  }
  return problems;
}
