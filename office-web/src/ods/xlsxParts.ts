// A workbook's parts, as an OpenDocument file is made of them (odsOf.ts): its
// ZIP read (zip.ts), a part's XML by its path, and where a part's
// relationships point. Names are matched by their local part alone, so a
// workbook written in the strict form reads as one in the usual form.
import { entriesOf, partOf, type Entry } from "../zip";

export type Related = { id: string; type: string; target: string; outside: boolean };

export type Parts = {
  xml: (path: string) => Promise<Document | null>;
  related: (path: string) => Promise<Related[]>;
};

/** The workbook's parts; null where the bytes are no ZIP. */
export function partsOf(bytes: Uint8Array): Parts | null {
  const entries = entriesOf(bytes);
  if (!entries) return null;
  const byName = new Map<string, Entry>(entries.map((entry) => [entry.name.replace(/^\/+/u, ""), entry]));
  const xml = async (path: string): Promise<Document | null> => {
    const entry = byName.get(path);
    if (!entry) return null;
    const read = new DOMParser().parseFromString(new TextDecoder().decode(await partOf(bytes, entry)), "application/xml");
    return read.getElementsByTagName("parsererror").length ? null : read;
  };
  const related = async (path: string): Promise<Related[]> => {
    const slash = path.lastIndexOf("/");
    const folder = path.slice(0, slash + 1);
    const read = await xml(`${folder}_rels/${path.slice(slash + 1)}.rels`);
    if (!read) return [];
    return all(read.documentElement, "Relationship").map((one) => {
      const outside = one.getAttribute("TargetMode") === "External";
      const target = one.getAttribute("Target") ?? "";
      return { id: one.getAttribute("Id") ?? "", type: (one.getAttribute("Type") ?? "").replace(/^.*\//u, ""), outside, target: outside ? target : resolved(folder, target) };
    });
  };
  return { xml, related };
}

/** A relationship's target, from the folder of the part it is of. */
function resolved(folder: string, target: string): string {
  const path = target.startsWith("/") ? target.slice(1).split("/") : [...folder.split("/").filter(Boolean), ...target.split("/")];
  const kept: string[] = [];
  for (const step of path) {
    if (step === "..") kept.pop();
    else if (step && step !== ".") kept.push(step);
  }
  return kept.join("/");
}

/** The elements of a name anywhere under one, in their order. */
export const all = (under: Element | Document, name: string): Element[] => [...under.getElementsByTagNameNS("*", name)];

/** The first element of a name under one. */
export const first = (under: Element | Document | null | undefined, name: string): Element | null => (under ? under.getElementsByTagNameNS("*", name)[0] ?? null : null);

/** The elements of a name straight within one: walked by siblings, as a sheet's cells are too many to copy into lists first. */
export function within(under: Element | null | undefined, name: string): Element[] {
  const found: Element[] = [];
  for (let child = under?.firstElementChild ?? null; child; child = child.nextElementSibling) if (child.localName === name) found.push(child);
  return found;
}

/** An attribute's value by its local name, whatever its prefix. */
export function attribute(of: Element | null | undefined, name: string): string | null {
  if (!of) return null;
  const plain = of.getAttribute(name);
  if (plain !== null) return plain;
  for (const one of of.attributes) if (one.localName === name) return one.value;
  return null;
}

/** An on/off attribute: on where it says so, else as `otherwise`. */
export function on(of: Element | null | undefined, name: string, otherwise = false): boolean {
  const value = attribute(of, name);
  return value === null ? otherwise : value === "1" || value === "true" || value === "on";
}

/** Text the file writes with _xHHHH_ for the characters XML can't carry, read back as they are. */
export const unescaped = (text: string): string => text.replace(/_x([0-9a-fA-F]{4})_/gu, (_, code: string) => String.fromCharCode(Number.parseInt(code, 16)));

/** A cell's place in A1 form, read: its column and row from 0; null for what isn't one. */
export function placeOf(reference: string): { col: number; row: number } | null {
  const found = /^\$?([A-Za-z]{1,3})\$?(\d+)$/u.exec(reference.trim());
  if (!found) return null;
  const col = columnOf(found[1]);
  const row = Number(found[2]) - 1;
  return col < 0 || row < 0 ? null : { col, row };
}

/** A column's letters, read as its number from 0; -1 past the last. */
export function columnOf(letters: string): number {
  let at = 0;
  for (const letter of letters.toUpperCase()) at = at * 26 + letter.charCodeAt(0) - 64;
  return at > 16384 ? -1 : at - 1;
}

/** A column's letters from its number from 0. */
export function lettersOf(col: number): string {
  let letters = "";
  for (let at = col + 1; at > 0; at = Math.floor((at - 1) / 26)) letters = String.fromCharCode(65 + ((at - 1) % 26)) + letters;
  return letters;
}

export type Range = { c1: number; r1: number; c2: number; r2: number };

/** A block of cells in A1 form ("B2:D4", or one cell); null for what isn't one. */
export function rangeOf(reference: string): Range | null {
  const [from, to = from] = reference.split(":");
  const one = placeOf(from);
  const two = placeOf(to);
  if (!one || !two) return null;
  return { c1: Math.min(one.col, two.col), r1: Math.min(one.row, two.row), c2: Math.max(one.col, two.col), r2: Math.max(one.row, two.row) };
}
