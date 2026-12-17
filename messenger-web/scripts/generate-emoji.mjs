// The messenger's emoji, as Slack names them: each emoji's short names
// (":thumbsup:" and the rest) and its character, in Slack's picker's
// categories and order. The names and order are iamcal's emoji-datasource
// (MIT), the data Slack's own names come from; this keeps what the picker,
// the ":" list and a message's ":name:" need, with the data's license — and
// which emoji take one skin tone (Slack's skin-tone-2 … -6), each the data's
// tone made as the screens make it: its modifier after the first character.
//
// It reads the emoji-datasource the main web app already pins (its
// devDependency), so the messenger adds no dependency of its own.
//
// Usage: node scripts/generate-emoji.mjs --write | --check

import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const source = resolve(here, "../../web/node_modules/emoji-datasource");
const out = resolve(here, "../src/emoji.generated.json");

// Slack's picker's categories, in its order: smileys and people one.
const CATEGORIES = [
  ["people", ["Smileys & Emotion", "People & Body"]],
  ["nature", ["Animals & Nature"]],
  ["food", ["Food & Drink"]],
  ["travel", ["Travel & Places"]],
  ["activity", ["Activities"]],
  ["objects", ["Objects"]],
  ["symbols", ["Symbols"]],
  ["flags", ["Flags"]],
];

const pkg = JSON.parse(readFileSync(resolve(source, "package.json"), "utf8"));
const data = JSON.parse(readFileSync(resolve(source, "emoji.json"), "utf8"));
const char = (unified) => String.fromCodePoint(...unified.split("-").map((hex) => parseInt(hex, 16)));
const TONES = ["1F3FB", "1F3FC", "1F3FD", "1F3FE", "1F3FF"];
// The data's tone of an emoji, made the screens' way; an emoji of two people
// has none of one tone.
const takesTone = (emoji) =>
  Boolean(emoji.skin_variations) &&
  TONES.every((tone) => {
    const [first, ...rest] = emoji.unified.split("-");
    if (rest[0] === "FE0F") rest.shift();
    return emoji.skin_variations[tone]?.unified === [first, tone, ...rest].join("-");
  });
const catalog = {
  source: `emoji-datasource@${pkg.version}`,
  license: readFileSync(resolve(source, "LICENSE"), "utf8"),
  categories: CATEGORIES.map(([id, names]) => ({
    id,
    emojis: data
      .filter((emoji) => names.includes(emoji.category))
      .sort((a, b) => a.sort_order - b.sort_order)
      .map((emoji) => [char(emoji.unified), ...emoji.short_names]),
  })),
  skin: data.filter(takesTone).sort((a, b) => a.sort_order - b.sort_order).map((emoji) => char(emoji.unified)),
};
const written = JSON.stringify(catalog) + "\n";

if (process.argv.includes("--write")) {
  writeFileSync(out, written);
  console.log(`generate-emoji: ${catalog.categories.reduce((sum, category) => sum + category.emojis.length, 0)} emoji from ${catalog.source}`);
} else if (process.argv.includes("--check")) {
  if (readFileSync(out, "utf8") !== written) {
    console.error("generate-emoji: src/emoji.generated.json is not what the data makes; run with --write");
    process.exit(1);
  }
  console.log("generate-emoji: src/emoji.generated.json matches the data");
} else {
  console.error("usage: node scripts/generate-emoji.mjs --write | --check");
  process.exit(2);
}
