// An app's manifest as words: written in JSON or YAML, told apart as the server
// tells them, and the line a problem in it is at.
import type { Problem } from "./model";

export type WrittenIn = "json" | "yaml";

/** A plain value as YAML writes it: quoted where it would read as another. */
function scalar(value: unknown): string {
  if (typeof value === "string") {
    const plain = /^[A-Za-z_/][\w ./#:@-]*$/.test(value) && !/^(true|false|null|yes|no|on|off|~)$/i.test(value) && !/: |#|:$/.test(value) && value.trim() === value;
    return plain ? value : JSON.stringify(value);
  }
  return value === null || value === undefined ? "null" : String(value);
}

/** A manifest written as YAML, as its page shows it. */
function toYaml(value: unknown, depth = 0): string {
  const pad = "  ".repeat(depth);
  if (Array.isArray(value)) {
    if (value.length === 0) return " []";
    return value.map((one) => {
      if (one && typeof one === "object") {
        const inner = toYaml(one, depth + 1).replace(/^\n/, "");
        return `\n${pad}- ${inner.trimStart()}`;
      }
      return `\n${pad}- ${scalar(one)}`;
    }).join("");
  }
  if (value && typeof value === "object") {
    const entries = Object.entries(value as Record<string, unknown>).filter(([, one]) => one !== undefined);
    if (entries.length === 0) return " {}";
    return entries.map(([key, one]) => (one && typeof one === "object" ? `\n${pad}${scalar(key)}:${toYaml(one, depth + 1)}` : `\n${pad}${scalar(key)}: ${scalar(one)}`)).join("");
  }
  return ` ${scalar(value)}`;
}

/** A manifest's words, in JSON or YAML. */
export const written = (manifest: unknown, as: WrittenIn) => (as === "json" ? `${JSON.stringify(manifest, null, 4)}\n` : `${toYaml(manifest).replace(/^\n/, "")}\n`);

/** Which of the two words are in: JSON begins with a brace, and so may what isn't written yet. */
export const writtenIn = (words: string): WrittenIn => (/^\s*(\{|$)/.test(words) ? "json" : "yaml");

/** The line of a manifest a problem is at, counted from 1: the one the server
 * says, or where the last name of its pointer is written after the names before
 * it — an item of a list there on the item's own —; 0 unknown. */
export function lineOf(words: string, problem: Problem): number {
  if (problem.line) return problem.line;
  const steps = (problem.pointer ?? "").split("/").filter((step) => step !== "");
  const lines = words.split("\n");
  let at = 0, named = false;
  for (const step of steps) {
    if (/^\d+$/.test(step)) {
      // Written one to a line after its list's name.
      const item = at + 1 + Number(step);
      if (named && /^\s*("[^"]*",?|- \S.*)\s*$/.test(lines[item] ?? "")) at = item;
      continue;
    }
    const found = lines.findIndex((line, index) => index >= at && (line.includes(`"${step}"`) || line.trimStart().replace(/^- /, "").startsWith(`${step}:`)));
    if (found < 0) return named ? at + 1 : 0;
    [at, named] = [found, true];
  }
  return named ? at + 1 : 0;
}
