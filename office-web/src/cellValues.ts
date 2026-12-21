// What a workbook's cells hold, as the file says it: numbers, words, and
// what formulas came to — to compare two versions of it (showEdits.ts).
import { entriesOf, partOf } from "./zip";

const plain = (xml: string) =>
  xml.replace(/<[^>]*>/gu, "").replace(/&lt;/gu, "<").replace(/&gt;/gu, ">").replace(/&quot;/gu, '"').replace(/&apos;/gu, "'").replace(/&#(\d+);/gu, (_, code: string) => String.fromCodePoint(Number(code))).replace(/&amp;/gu, "&");
const said = (tag: string, name: string) => new RegExp(`\\s${name}="([^"]*)"`, "u").exec(tag)?.[1];
const columnAt = (letters: string) => [...letters].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0) - 1;

/**
 * Each sheet's cells by its name: what each holds, by "row,column" from
 * zero. `hidden`, given, takes each sheet's rows hidden in it, by its name.
 */
export async function cellValues(bytes: Uint8Array, hidden?: Map<string, Set<number>>): Promise<Map<string, Map<string, string>>> {
  const entries = new Map((entriesOf(bytes) ?? []).map((entry) => [entry.name, entry]));
  const part = async (path: string) => {
    const entry = entries.get(path);
    return entry ? new TextDecoder().decode(await partOf(bytes, entry)) : "";
  };
  // A reading beside the letters of a word (rPh) is no part of it.
  const strings = [...(await part("xl/sharedStrings.xml")).matchAll(/<(?:\w+:)?si\b[^>]*?(?:\/>|>([\s\S]*?)<\/(?:\w+:)?si>)/gu)]
    .map(([, item]) => plain((item ?? "").replace(/<(?:\w+:)?rPh\b[\s\S]*?<\/(?:\w+:)?rPh>/gu, "")));
  const targets = new Map([...(await part("xl/_rels/workbook.xml.rels")).matchAll(/<(?:\w+:)?Relationship\s[^>]*>/gu)].map(([tag]) => [said(tag, "Id"), said(tag, "Target") ?? ""]));
  const sheets = new Map<string, Map<string, string>>();
  for (const [tag] of (await part("xl/workbook.xml")).matchAll(/<(?:\w+:)?sheet\s[^>]*>/gu)) {
    const target = targets.get(/\s(?:\w+:)id="([^"]*)"/u.exec(tag)?.[1]) ?? "";
    const cells = new Map<string, string>();
    const unseen = new Set<number>();
    sheets.set(plain(said(tag, "name") ?? ""), cells);
    hidden?.set(plain(said(tag, "name") ?? ""), unseen);
    let row = -1;
    let column = -1;
    for (const [whole, what, inside] of (await part(target.startsWith("/") ? target.slice(1) : `xl/${target}`))
      .matchAll(/<(?:\w+:)?(row|c)\b(?:[^>"]|"[^"]*")*?(?:\/>|>(?:((?:(?!<\/?(?:\w+:)?(?:c|row)\b)[\s\S])*)<\/(?:\w+:)?c>)?)/gu)) {
      const open = whole.slice(0, whole.indexOf(">") + 1);
      const at = said(open, "r");
      if (what === "row") {
        row = at ? Number(at) - 1 : row + 1;
        if (hidden && /^(?:1|true)$/u.test(said(open, "hidden") ?? "")) unseen.add(row);
        column = -1;
        continue;
      }
      column = at ? columnAt(/^[A-Z]+/u.exec(at)?.[0] ?? "A") : column + 1;
      const value = /<(?:\w+:)?v\b[^>]*>([\s\S]*?)<\/(?:\w+:)?v>/u.exec(inside ?? "")?.[1];
      const words = said(open, "t") === "s" ? strings[Number(value)] : said(open, "t") === "inlineStr" ? plain(inside ?? "") : plain(value ?? "");
      if (words) cells.set(`${row},${column}`, words);
    }
  }
  return sheets;
}
