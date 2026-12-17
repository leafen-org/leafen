// The emoji's names on a Korean screen: each emoji of emoji.generated.json by
// its name in Korean, as the picker's footer, a reaction's name and the quick
// reactions' labels say it on a Korean Slack — its words joined by "_" — and
// the Korean words a search finds it by. The names are Unicode's CLDR
// annotations (Unicode License v3, kept with them), read from a release of
// unicode-org/cldr-json: cldr-annotations-full's annotations/ko and
// cldr-annotations-derived-full's annotationsDerived/ko (a skin tone's,
// a flag's, a keycap's).
//
// Usage: node scripts/generate-emoji-ko.mjs <annotations.json> <derived.json> <LICENSE> --write | --check

import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const catalog = JSON.parse(readFileSync(resolve(here, "../src/emoji.generated.json"), "utf8"));
const out = resolve(here, "../src/emoji.ko.generated.json");
const [annotationsPath, derivedPath, licensePath, mode] = process.argv.slice(2);
if (!annotationsPath || !derivedPath || !licensePath || !["--write", "--check"].includes(mode)) {
  console.error("usage: node scripts/generate-emoji-ko.mjs <annotations.json> <derived.json> <LICENSE> --write | --check");
  process.exit(2);
}
const annotations = JSON.parse(readFileSync(annotationsPath, "utf8")).annotations;
const derived = JSON.parse(readFileSync(derivedPath, "utf8")).annotationsDerived;
const said = { ...derived.annotations, ...annotations.annotations };
// An emoji's character as CLDR keys it: without the variation selector.
const bare = (char) => char.replace(/️/g, "");

const names = {};
const words = {};
for (const category of catalog.categories) {
  for (const [char, name] of category.emojis) {
    const one = said[char] ?? said[bare(char)];
    const title = one?.tts?.[0];
    if (!title) continue;
    // A name inside ":…:": its words joined by "_", no ":" or "," of its own.
    names[name] = title.replace(/[:,]/g, " ").trim().replace(/\s+/g, "_");
    const found = [...new Set((one.default ?? []).map((word) => word.trim()).filter((word) => word && word !== title))];
    if (found.length) words[name] = found;
  }
}

const made = `${JSON.stringify(
  { source: "unicode-org/cldr-json, annotations and annotationsDerived (ko)", license: readFileSync(licensePath, "utf8"), names, words },
  null,
  1,
)}\n`;
if (mode === "--write") {
  writeFileSync(out, made);
  console.log(`emoji.ko.generated.json: ${Object.keys(names).length} names`);
} else if (readFileSync(out, "utf8") !== made) {
  console.error("emoji.ko.generated.json is not what the script makes: run it with --write");
  process.exit(1);
}
