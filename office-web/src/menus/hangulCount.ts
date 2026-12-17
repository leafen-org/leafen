// Tools › Word count for a Hangul file, as the original counts: the words and
// letters of its text, read from the file as the studio writes it (HWPX, its
// sections' paragraphs), and its pages as the studio lays them out.
import { entriesOf, partOf } from "../zip";

export type Counted = { pages: number; words: number; charactersWithSpaces: number; characters: number };

/** The text of an HWPX file's sections, a paragraph a line: each paragraph's own runs together, a table's cells their own paragraphs. */
async function textOf(bytes: Uint8Array): Promise<string> {
  const sections = (entriesOf(bytes) ?? []).filter(({ name }) => /^Contents\/section\d+\.xml$/u.test(name))
    .sort((one, other) => Number(/\d+/u.exec(one.name)?.[0]) - Number(/\d+/u.exec(other.name)?.[0]));
  const lines: string[] = [];
  for (const section of sections) {
    const xml = new DOMParser().parseFromString(new TextDecoder().decode(await partOf(bytes, section)), "application/xml");
    const paragraphs = new Map<Element, string>();
    for (const run of Array.from(xml.getElementsByTagNameNS("*", "t"))) {
      let paragraph = run.parentElement;
      while (paragraph && paragraph.localName !== "p") paragraph = paragraph.parentElement;
      if (paragraph) paragraphs.set(paragraph, (paragraphs.get(paragraph) ?? "") + (run.textContent ?? ""));
    }
    lines.push(...paragraphs.values());
  }
  return lines.join("\n");
}

/** What the file has, counted as the original's Word count window says it. */
export async function countHangul(hwpx: Uint8Array, pages: number): Promise<Counted> {
  const text = await textOf(hwpx);
  return {
    pages,
    words: text.split(/\s+/u).filter(Boolean).length,
    charactersWithSpaces: text.replace(/\n/gu, "").length,
    characters: text.replace(/\s/gu, "").length,
  };
}
