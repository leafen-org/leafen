// The ground a service's page is drawn on, taken from its own style sheets as
// it builds: what they say of the page itself — its background, its light or
// dark, its height and margin — and the colors that background names, in each
// look and each set of colors. The page holds these few lines (servicePage.mjs)
// so it is on its own ground as soon as it has come, and they never differ
// from the sheets that come after, being theirs.
import { readFileSync } from "node:fs";

const PAGE = /^(?:html|body|:root)(?:\[[^\]]*\]|:not\([^)]*\))*$/u;
const OF_THE_PAGE = ["background", "background-color", "color-scheme", "height", "margin"];

/** The rules of a sheet that stand in no at-rule: their selectors for the page itself, and what they declare. */
function rulesOf(sheet) {
  const text = readFileSync(sheet, "utf8").replace(/\/\*[\s\S]*?\*\//gu, "");
  const rules = [];
  let depth = 0;
  let from = 0;
  let selector = "";
  for (let at = 0; at < text.length; at += 1) {
    if (text[at] === "{") {
      if (depth === 0) selector = text.slice(from, at).trim();
      depth += 1;
      if (depth === 1) from = at + 1;
    } else if (text[at] === "}") {
      depth -= 1;
      if (depth !== 0) continue;
      const pages = selector.startsWith("@") ? [] : selector.split(/,(?![^(]*\))/u).map((one) => one.trim()).filter((one) => PAGE.test(one));
      if (pages.length) rules.push({ pages, declared: text.slice(from, at).split(";").map((one) => one.trim().replace(/\s+/gu, " ")).filter(Boolean) });
      from = at + 1;
    } else if (text[at] === ";" && depth === 0) from = at + 1;
  }
  return rules;
}

const nameOf = (declaration) => declaration.slice(0, declaration.indexOf(":")).trim();
const colorsIn = (declaration) => [...declaration.matchAll(/var\((--[\w-]+)/gu)].map(([, name]) => name);

/** The ground's rules as `sheets` (their paths, in the order the page takes them) write them. */
export function groundOf(sheets) {
  const rules = sheets.flatMap(rulesOf);
  const all = rules.flatMap(({ declared }) => declared);
  const names = new Set(OF_THE_PAGE);
  const look = all.filter((one) => names.has(nameOf(one)));
  while (look.length) {
    for (const color of colorsIn(look.pop())) {
      if (names.has(color)) continue;
      names.add(color);
      look.push(...all.filter((one) => nameOf(one) === color));
    }
  }
  const ground = rules.map(({ pages, declared }) => ({ pages, kept: declared.filter((one) => names.has(nameOf(one))) })).filter(({ kept }) => kept.length)
    .map(({ pages, kept }) => `${pages.join(",")}{${kept.join(";")}}`).join("");
  if (!ground.includes("background")) throw new Error(`groundOf: no background of the page in ${sheets.join(", ")}`);
  return ground;
}
