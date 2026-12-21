// What the screens ask of the server is always answered to the reader: a
// call whose answer is dropped — `void callMethod(…);`, `await callMethod(…);`
// on their own — makes something refused look done. This check refuses them in
// src: a change goes through act() (src/act.ts), which says what was refused,
// and a read through something that handles its answer. A read that failed
// is never none: an answer's list or count put in place as [] or 0 where it
// wasn't ok is refused too (useRead, useEvery say why, and ask again), and so
// is a read whose failure goes unsaid — `.then((answer) => answer.ok && …)`,
// `if (!answer.ok) return;`, `if (answer.ok) setThat(…)` and a .then taking
// `answer.ok ? what : undefined` (or null) with nothing said otherwise, after
// callMethod — unless a `// quiet:` line just above
// says why nothing need be said: what was there stays and it is read again,
// or what it would add can wait.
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
const unsaid = [];
// A .then that answers some refusals by name — `if (answer.ok …) … else if
// (answer.error === …) …` — and no other: every other failure (the network,
// a server too busy) goes unsaid, and what wasn't read is left out as none.
const someAnswered = [];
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
  for (const match of text.matchAll(/callMethod\(/g)) {
    const close = end(text, match.index);
    const then = text.slice(close).match(/^\s*\.then\(\s*\(?(\w+)\)?\s*=>/);
    if (!then) continue;
    const body = text.slice(close + then.index + then[0].length, end(text, close + then.index));
    const named = new RegExp(`\\bif \\(${then[1]}\\.ok\\b`).test(body) && new RegExp(`\\belse if \\(${then[1]}\\.error ===`).test(body);
    const at = `${relative(root, file)}:${text.slice(0, match.index).split("\n").length}`;
    if (named && !/\belse\b(?!\s+if\b)/.test(body)) someAnswered.push(at);
    // `answer.ok ? what : undefined` (or null) and nothing else said of the
    // answer: what wasn't read is the same as there being none.
    const quiet = /\/\/ quiet:/.test(text.slice(0, match.index).split("\n").slice(-2).join("\n"));
    const none = new RegExp(`\\b${then[1]}\\.ok \\?[^\\n]*: (undefined|null)\\b`).test(body);
    const told = new RegExp(`\\b${then[1]}\\.error\\b|\\belse\\b|[wW]hy|[fF]ail`).test(body);
    if (none && !told && !quiet) unsaid.push(at);
  }
  const lines = text.split("\n");
  for (const [at, line] of lines.entries()) {
    const none = /\.ok \? .*: (\[\]|0)\)?\)?;/.test(line);
    const unread = /\(answer\) =>\s*set[A-Z]\w*\(.*\blist<.*\?\? \[\]/.test(line);
    if (none || unread) emptied.push(`${relative(root, file)}:${at + 1}`);
    // A read's failure dropped: kept only on the ok, or returned from unsaid.
    const before = lines.slice(Math.max(0, at - 3), at);
    const quiet = /\/\/ quiet:/.test(lines[at - 1] ?? "");
    const kept = /\bcallMethod\(.*\.then\(\(?answer\)? => answer\.ok &&/.test(line);
    // From the read's own call on: another's handling above it is not this one's.
    const from = before.findLastIndex((one) => /\bcallMethod\(/.test(one));
    const read = from >= 0;
    const since = read ? before.slice(from) : [];
    const left = /^\s*if \(!answer\.ok\) return;/.test(line) && read && !since.some((one) => /answer\.error/.test(one));
    const said = [...since.slice(1), ...lines.slice(at + 1, at + 4)].some((one) => /answer\.error|sayWhy|[wW]hy\(|Refusal\(|answered\(|\belse\b/.test(one));
    const only = /^\s*if \(answer\.ok\) \(?set[A-Z]\w*\(/.test(line) && read && !said;
    if ((kept || left || only) && !quiet) unsaid.push(`${relative(root, file)}:${at + 1}`);
  }
}
if (emptied.length > 0) {
  console.error(`check-answers: a read that failed is shown as none here (say why and ask again: src/useRead.ts, src/useEvery.ts):\n  ${emptied.join("\n  ")}`);
  process.exit(1);
}
if (unsaid.length > 0) {
  console.error(`check-answers: a read's failure goes unsaid here (say why and ask again: src/useRead.ts, or a \`// quiet:\` line above on why nothing need be said):\n  ${unsaid.join("\n  ")}`);
  process.exit(1);
}
if (someAnswered.length > 0) {
  console.error(`check-answers: some refusals are answered here and every other failure dropped (say why and ask again: src/FailedLine.tsx ReadFailed):\n  ${someAnswered.join("\n  ")}`);
  process.exit(1);
}
if (found.length > 0) {
  console.error(`check-answers: the server's answer is dropped here (use act() from src/act.ts, or handle it):\n  ${found.join("\n  ")}`);
  process.exit(1);
}
console.log("check-answers: every call's answer is handled");
