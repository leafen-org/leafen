// Makes the template files the office's homes start new files from
// (src/templates/<language>/<kind>/<id>.<ending>), from the content beside
// this script: node scripts/templates/make.mjs [kind]. The picture beside each
// (.webp) is its first page as the office draws it to read (src/read.ts), the
// top of it at the card's proportions (Templates.tsx), taken again by hand
// when a template changes.
import { mkdirSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { documents } from "./documents.mjs";
import { docx } from "./docx.mjs";
import { hangul } from "./hangul.mjs";
import { hwpx } from "./hwpx.mjs";
import { presentations } from "./presentations.mjs";
import { pptx } from "./pptx.mjs";
import { spreadsheets } from "./spreadsheets.mjs";
import { xlsx } from "./xlsx.mjs";

const kinds = {
  document: [documents, ({ look, blocks }, name, t, language) => docx(name, look, blocks(t), language), "docx"],
  spreadsheets: [spreadsheets, ({ look, sheets }, name, t, language) => xlsx(name, look, sheets(t), language), "xlsx"],
  presentation: [presentations, ({ look, slides }, name, t, language) => pptx(name, look, slides(t), language), "pptx"],
  hwp: [hangul, ({ look, blocks }, name, t) => hwpx(name, look, blocks(t)), "hwpx"],
};
const out = resolve(import.meta.dirname, "../../src/templates");
// What the gallery shows of each: its kind's, in the order their content has them. Its name is a word of the screens'
// (src/templates.ts); a file has its own in its properties, in its language.
const listed = Object.fromEntries(Object.entries(kinds).map(([kind, [list]]) => [kind, list.map(({ id, category }) => ({ id, category }))]));
writeFileSync(`${out}/index.json`, `${JSON.stringify(listed, null, 1)}\n`);
for (const [kind, [list, make, ending]] of Object.entries(kinds)) {
  if (process.argv[2] && process.argv[2] !== kind) continue;
  for (const [at, language] of ["ko", "en"].entries()) {
    const t = (...words) => words[at];
    mkdirSync(`${out}/${language}/${kind}`, { recursive: true });
    for (const template of list) writeFileSync(`${out}/${language}/${kind}/${template.id}.${ending}`, make(template, template.name[at], t, language));
  }
  console.log(`${kind}: ${list.length} templates in two languages`);
}
