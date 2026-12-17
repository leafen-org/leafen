// What the screens ask of the server is always answered to the reader: a
// call whose answer is dropped — `void callMethod(…);`, `await callMethod(…);`
// on their own — makes something refused look done. This check refuses them in
// src: a change goes through act() (src/act.ts), which says what was refused,
// and a read through something that handles its answer. A read that failed
// is never none: an answer's list or count put in place as [] or 0 where it
// wasn't ok is refused too (useRead, useEvery say why, and ask again).
//
//   node scripts/check-answers.mjs
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const source = join(root, "src");

function files(folder) {
  return readdirSync(folder, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory() ? files(join(folder, entry.name)) : /\.tsx?$/.test(entry.name) ? [join(folder, entry.name)] : [],
  );
}

// Where a call that began at an index ends: its closing parenthesis.
function end(text, from) {
  let depth = 0;
  for (let at = text.indexOf("(", from); at < text.length; at++) {
    if (text[at] === "(") depth++;
    else if (text[at] === ")" && --depth === 0) return at + 1;
  }
  return text.length;
}

const found = [];
const emptied = [];
for (const file of files(source)) {
  const text = readFileSync(file, "utf8");
  // A statement of its own — after a brace, a semicolon, an if's condition,
  // an else, an && or || —, or an arrow's body that answers nothing.
  for (const match of text.matchAll(/(?:^|[;{}]|=>|,|\(|\)|\belse|&&|\|\|)\s*(void|await) callMethod\(/gm)) {
    const call = match.index + match[0].lastIndexOf("callMethod");
    const after = text.slice(end(text, call)).match(/^\s*(.)/)?.[1] ?? "";
    // `await` handed on (an argument, a comparison) and a .then are read.
    if (after === "." || (match[1] === "await" && !/^[\s]*;/.test(text.slice(end(text, call)))) || (match[1] === "await" && /[(,]\s*await callMethod\($/.test(match[0]))) continue;
    found.push(`${relative(root, file)}:${text.slice(0, call).split("\n").length}`);
  }
  for (const [at, line] of text.split("\n").entries()) {
    const none = /\.ok \? .*: (\[\]|0)\)?\)?;/.test(line);
    const unread = /\(answer\) =>\s*set[A-Z]\w*\(.*\blist<.*\?\? \[\]/.test(line);
    if (none || unread) emptied.push(`${relative(root, file)}:${at + 1}`);
  }
}
if (emptied.length > 0) {
  console.error(`check-answers: a read that failed is shown as none here (say why and ask again: src/useRead.ts, src/useEvery.ts):\n  ${emptied.join("\n  ")}`);
  process.exit(1);
}
if (found.length > 0) {
  console.error(`check-answers: the server's answer is dropped here (use act() from src/act.ts, or handle it):\n  ${found.join("\n  ")}`);
  process.exit(1);
}
console.log("check-answers: every call's answer is handled");
