// What a sheet's protection allows, kept. The spreadsheet's engine reads of it what its own commands ask about and
// writes the rest shut: a sheet whose objects, links or scenarios might be changed allowed none of them once the file
// was saved, whatever had been changed in it. A protection the engine writes now as it wrote it of the file untouched
// — nobody protected the sheet anew here — goes back as the file had it.

import { workbook } from "./cell-runs.js";
import { bytesOf } from "./zip-parts.js";

const decoder = new TextDecoder();
const element = /<(?:[\w.-]+:)?sheetProtection\b[^>]*?(?:\/>|>\s*<\/(?:[\w.-]+:)?sheetProtection>)/u;

/** A sheet's protection, as its part has it after its cells; null for none. */
function protectionIn(xml) {
  const cells = xml.lastIndexOf("sheetData");
  return element.exec(xml.slice(Math.max(0, cells)))?.[0] ?? null;
}

/** Each sheet's protection, by the sheet's name. */
async function protections(zip) {
  const { sheets } = await workbook(zip);
  const found = await Promise.all([...sheets].map(async ([name, part]) => [name, protectionIn(decoder.decode(await bytesOf(zip, part) ?? new Uint8Array()))]));
  return new Map(found.filter(([, protection]) => protection));
}

/** The protections of the file opened that the engine writes otherwise, untouched as they are: what the file had and what the engine writes. */
export async function openedProtections(original, untouched) {
  const had = await protections(original);
  if (!had.size) return new Map();
  const written = await protections(untouched);
  return new Map([...had].filter(([name, was]) => written.has(name) && written.get(name) !== was).map(([name, was]) => [name, { was, then: written.get(name) }]));
}

/** The parts of a save with the protections that go back in them; `parts` are those kept already, which go on from there. */
export async function keepProtections(opened, now, parts) {
  if (!opened.size) return [];
  const { sheets } = await workbook(now);
  const kept = await Promise.all([...opened].map(async ([name, { was, then }]) => {
    const part = sheets.get(name);
    if (!part) return [];
    const held = parts.get(part);
    const xml = typeof held === "string" ? held : decoder.decode(held ?? await bytesOf(now, part) ?? new Uint8Array());
    const at = xml.lastIndexOf(then);
    return at < 0 ? [] : [[part, `${xml.slice(0, at)}${was}${xml.slice(at + then.length)}`]];
  }));
  return kept.flat();
}
