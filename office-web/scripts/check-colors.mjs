// The office's screens, as the drive's, name colours by token only. A colour
// is written once, in the palette blocks of src/styles-palette.css (between
// "palette:start" and "palette:end"): the office's first set, and Leafen's,
// which the screens ship with. Anywhere else a hex colour, rgb()/hsl() or a
// named colour is refused, so changing Leafen's set never touches a screen and
// the first set stays whole. A line that carries data the API gives (not a
// colour a screen picks) says so with "check-colors: data".
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../src/", import.meta.url));
const hex = /#[0-9a-fA-F]{3,8}\b/;
const functions = /\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const named = /(?<![\w-])(?:white|black|red|green|blue|gray|grey|yellow|orange|purple|pink|silver|navy|teal|maroon)(?![\w-])/;

const files = [];
(function walk(folder) {
  for (const name of readdirSync(folder)) {
    const path = join(folder, name);
    if (statSync(path).isDirectory()) walk(path);
    else if (/\.(css|tsx?)$/.test(name)) files.push(path);
  }
})(root);

const found = [];
for (const path of files) {
  const css = path.endsWith(".css");
  let inPalette = false;
  readFileSync(path, "utf8")
    .split("\n")
    .forEach((line, index) => {
      if (line.includes("palette:start")) inPalette = true;
      if (line.includes("palette:end")) inPalette = false;
      if ((css && inPalette) || line.includes("check-colors: data")) return;
      const code = css ? line.replace(/\/\*.*?\*\//g, "") : line.replace(/\/\/.*$/, "");
      const strings = css ? code : (code.match(/(["'`])(?:\\.|(?!\1).)*\1/g) ?? []).join(" ");
      if (hex.test(strings) || functions.test(strings) || (css && named.test(code.replace(/white-space/g, "")))) {
        found.push(`${relative(root, path)}:${index + 1}: ${line.trim().slice(0, 120)}`);
      }
    });
}
if (found.length) {
  console.error("Colours written outside the palette (name them by token, set them in src/styles-palette.css's palette):");
  for (const line of found) console.error("  " + line);
  process.exit(1);
}
console.log(`no colours outside the palette in ${files.length} files`);
