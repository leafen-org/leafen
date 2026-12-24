// The messenger's screens name a color only through the tokens of
// src/palettes.css and the themes' files (themes-dark.css, themes-light.css,
// themes-paired-dark.css, themes-paired-light.css, themes.css): a theme then
// changes every color at once, and nothing but color moves. This check refuses a raw color — #hex, rgb(), rgba(), hsl(),
// hsla(), hwb(), lab(), lch(), oklab(), oklch(), color() — in any other file
// under src. Keywords that are no color of their own (transparent,
// currentColor, inherit) pass. It refuses too a token that a set lacks: each
// of the page's sets, dark and light, names every token the screens use but
// a theme's own, and each theme, dark and light, names every one of those
// that purple's dark set names.
//
//   node scripts/check-colors.mjs
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const source = join(root, "src");
const palettes = join(source, "palettes.css");
const themeFiles = ["themes-dark.css", "themes-light.css", "themes-paired-dark.css", "themes-paired-light.css"].map((name) => join(source, name));
const colorFiles = [palettes, ...themeFiles, join(source, "themes.css")];
const rawColor = /#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/g;

function files(folder) {
  return readdirSync(folder, { withFileTypes: true }).flatMap((entry) => {
    const path = join(folder, entry.name);
    if (entry.isDirectory()) return files(path);
    return /\.(?:css|tsx?)$/.test(entry.name) ? [path] : [];
  });
}

const found = [];
const used = new Set();
for (const file of files(source)) {
  if (colorFiles.includes(file)) continue;
  const text = readFileSync(file, "utf8");
  for (const [, token] of text.matchAll(/var\((--m-[a-z-]+)/g)) used.add(token);
  text
    .split("\n")
    .forEach((line, index) => {
      // An SVG path's data and a URL fragment are no colors.
      const code = line.replace(/\bd="[^"]*"/g, "").replace(/https?:\/\/\S+/g, "");
      for (const match of code.matchAll(rawColor)) {
        found.push(`${relative(root, file)}:${index + 1}: ${match[0]}`);
      }
    });
}
if (found.length > 0) {
  console.error("check-colors: name these colors through a token of src/palettes.css:");
  for (const line of found) console.error(`  ${line}`);
  process.exit(1);
}
// The page's sets, dark and light, and each theme's, dark and light.
const blocks = (file) => [...readFileSync(file, "utf8").matchAll(/([^{}]+)\{([^{}]*)\}/g)];
const named = (body) => new Set([...body.matchAll(/(--m-[a-z-]+):/g)].map(([, token]) => token));
const themes = themeFiles.flatMap(blocks).filter(([, , body]) => body.includes("--m-theme-deep:"));
const own = themes.length > 0 ? named(themes[0][2]) : new Set();
const sets = blocks(palettes).filter(([, , body]) => body.includes("--m-view:"));
const label = (name) => name.trim().split("\n").pop();
const lacking = [
  ...sets.flatMap(([, name, body]) =>
    [...used].filter((token) => token !== "--m-font" && !own.has(token) && !body.includes(`${token}:`)).map((token) => `${label(name)} lacks ${token}`),
  ),
  ...themes.flatMap(([, name, body]) => [...own].filter((token) => !body.includes(`${token}:`)).map((token) => `${label(name)} lacks ${token}`)),
];
if (sets.length < 2 || themes.length < 4 || lacking.length > 0) {
  console.error(`check-colors: ${sets.length} page sets (2 wanted), ${themes.length} theme sets (4 or more wanted)`);
  for (const line of lacking) console.error(`  ${line}`);
  process.exit(1);
}
// What the apps are told a person's color is (users.info): the light page's, in the order nameColors.ts names them.
const told = [...(/nameColors = [^{]*\{([^}]*)\}/.exec(readFileSync(join(root, "..", "internal", "messenger", "name_colors.go"), "utf8"))?.[1] ?? "").matchAll(/"([0-9a-f]{6})"/g)].map(([, hex]) => hex);
const light = sets.find(([, name]) => name.includes('[data-mode="light"]'))?.[2] ?? "";
const names = [...(/COLORS = \[([^\]]*)\]/.exec(readFileSync(join(source, "nameColors.ts"), "utf8"))?.[1] ?? "").matchAll(/"([a-z]+)"/g)].map(([, name]) => name);
const drawn = names.map((name) => (new RegExp(`--m-name-${name}: rgb\\((\\d+), (\\d+), (\\d+)\\)`).exec(light) ?? []).slice(1).map((part) => Number(part).toString(16).padStart(2, "0")).join(""));
if (names.length === 0 || told.join() !== drawn.join()) {
  console.error(`check-colors: internal/messenger/name_colors.go tells other colors than palettes.css draws:\n  ${told.join(" ")}\n  ${drawn.join(" ")}`);
  process.exit(1);
}
console.log(`check-colors: the screens name every color through src/palettes.css and ${themes.length / 2} themes`);
