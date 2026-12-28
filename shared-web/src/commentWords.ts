// Where the words a comment was made on are in another version of its file. A place in one version may hold other
// words in the next, so a comment made on another is found by its words alone: by their letters, as a selection, a page
// and a PDF each write spaces and line ends their own way. They are taken for the ones it was made on only where they
// are there once and whole: the same words twice, or within a longer word or number, may be others.
import { useEffect, useLayoutEffect, useState, type RefObject } from "react";
import { pagesOf, QUOTED_MOST, rangeAt, standApart, textNodes, textOf, type Region } from "./commentParts";
import type { PdfDocument } from "./pdfPages";

/** What a document says, its letters one after another with no spaces, and before which of them something parts it from the one before. */
type Said = {
  letters: string; parted: Set<number>; parts: { page?: number; from: number }[];
  /** Where two of its runs meet, and whether they are lines or blocks apart. */
  met: Map<number, () => boolean>;
};
/** A comment's words looked for; `kept`, where they were in this very version, which may be shown another way: as it is written, or as it reads. */
export type Sought = { id: string; words: string; kept?: Region };

const nothing = (): Said => ({ letters: "", parted: new Set(), met: new Map(), parts: [] });
/** Adds a run of text to what is said. */
function say(said: Said, text: string) {
  text.split(/\s+/u).forEach((word, at) => {
    if (at) said.parted.add(said.letters.length);
    said.letters += word;
  });
}

/** What is drawn in the page, of a kind whose words are drawn whole; null till anything is. */
function saidIn(doc: HTMLElement): Said | null {
  const text = textOf(doc), pages = text ? [text] : pagesOf(doc);
  if (!pages.length) return null;
  const said = nothing();
  for (const part of pages) {
    said.parts.push({ ...(text ? {} : { page: Number(part.dataset.page) }), from: said.letters.length });
    said.parted.add(said.letters.length);
    let before: Text | null = null;
    for (const { node } of textNodes(part)) {
      const last = before, at = said.letters.length;
      if (last) said.met.set(at, () => standApart(last, node));
      say(said, node.data);
      if (said.letters.length > at) before = node;
    }
  }
  return said;
}

const read = new WeakMap<PdfDocument, Promise<Said>>();
/** What a PDF says, page after page, drawn yet or not. */
function saidBy(pdf: PdfDocument): Promise<Said> {
  const reading = read.get(pdf) ?? (async () => {
    const said = nothing();
    for (let page = 0; page < pdf.numPages; page++) {
      said.parts.push({ page, from: said.letters.length });
      said.parted.add(said.letters.length);
      const { items }: { items: { str?: string; hasEOL?: boolean }[] } = await (await pdf.getPage(page + 1)).getTextContent();
      for (const { str = "", hasEOL } of items) {
        say(said, str);
        if (hasEOL) said.parted.add(said.letters.length);
      }
    }
    return said;
  })();
  read.set(pdf, reading);
  return reading;
}

/** A letter or a number of a script that parts its words with spaces. */
const spaced = /[\p{L}\p{M}\p{N}]/u, unspaced = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}]/u;
const inWord = (letter: string) => spaced.test(letter) && !unspaced.test(letter);
const hangul = /\p{Script=Hangul}/u;

/**
 * Whether the letters from one place to another are words of their own there, not a part of a longer one. A Korean
 * word's ending may follow them, and anything may where the words were `cut` as they were kept.
 */
function whole({ letters, parted, met }: Said, from: number, to: number, cut: boolean): boolean {
  const apart = (at: number) => at <= 0 || at >= letters.length || parted.has(at) || met.get(at)?.() === true;
  const [first, last] = [letters.slice(from, from + 2), letters.slice(Math.max(from, to - 2), to)];
  const before = apart(from) ? "" : letters.slice(Math.max(0, from - 2), from), after = cut || apart(to) ? "" : letters.slice(to, to + 2);
  // 2,640 in 12,640, or 2 in 2.5.
  if (/^\p{N}/u.test(first) && /\p{N}[.,]?$/u.test(before) || /\p{N}$/u.test(last) && /^[.,]?\p{N}/u.test(after)) return false;
  const [head, tail] = [[...first][0] ?? "", [...last].at(-1) ?? ""], [ahead, behind] = [[...before].at(-1) ?? "", [...after][0] ?? ""];
  return !(inWord(head) && inWord(ahead)) && !(inWord(tail) && inWord(behind) && !hangul.test(behind));
}

const lettersOf = (words: string) => words.replace(/\s+/gu, "");

/** Where words are in what is said, where they are there once: the part of each page they are on. */
function placeOf(said: Said, words: string): Region[] {
  const wanted = lettersOf(words);
  if (!wanted) return [];
  const all: number[] = [];
  for (let at = said.letters.indexOf(wanted); at >= 0 && all.length < 2; at = said.letters.indexOf(wanted, at + 1)) if (whole(said, at, at + wanted.length, words.length >= QUOTED_MOST)) all.push(at);
  if (all.length !== 1) return [];
  const [from] = all, to = from + wanted.length;
  return said.parts.flatMap(({ page, from: start }, part) => {
    const end = said.parts[part + 1]?.from ?? said.letters.length, [first, last] = [Math.max(from, start), Math.min(to, end)];
    return first < last ? [{ page, letters: { start: first - start, length: last - first, of: end - start } }] : [];
  });
}

/** Where they were made on is where they still are, in a text shown as it was then. */
function stands(doc: HTMLElement, { words, kept }: Sought): Region[] | null {
  const text = textOf(doc);
  if (!kept?.text || !text) return null;
  const range = rangeAt(text, kept.text.start, kept.text.length);
  // Markdown alone is shown two ways, each with a text of its own.
  return !text.closest(".pv-markdown") || (range && lettersOf(range.toString()).startsWith(lettersOf(words))) ? [kept] : null;
}

/**
 * Changes as the words drawn may have moved in their page, while places are told `by` them: a document goes on settling
 * once it is drawn, as its fonts come and a slide's words are made to fit their box.
 */
export function useSettling(doc: RefObject<HTMLElement | null>, by: boolean): number {
  const [times, setTimes] = useState(0);
  useEffect(() => {
    const root = doc.current;
    if (!by || !root) return;
    let frame = 0;
    const again = () => void (frame ||= requestAnimationFrame(() => ((frame = 0), setTimes((before) => before + 1))));
    const moved = new MutationObserver(again);
    moved.observe(root, { attributes: true, attributeFilter: ["style", "class"], subtree: true });
    document.fonts.addEventListener("loadingdone", again);
    return () => {
      cancelAnimationFrame(frame);
      moved.disconnect();
      document.fonts.removeEventListener("loadingdone", again);
    };
  }, [doc, by]);
  return times;
}

const none = new Map<string, Region[]>();
/** Where the words of each are in the document as it is drawn now, none where they aren't there; one not looked for yet isn't in it. */
export function useMovedWords(sought: Sought[], doc: RefObject<HTMLElement | null>, pdf: PdfDocument | null, drawn: number): Map<string, Region[]> {
  const [held, setHeld] = useState({ key: "[]", pdf, found: none });
  const key = JSON.stringify(sought);
  useLayoutEffect(() => {
    const root = doc.current;
    if (!root || key === "[]") return;
    const put = (said: Said) => {
      const found = new Map((JSON.parse(key) as Sought[]).map((one) => [one.id, stands(root, one) ?? placeOf(said, one.words)]));
      setHeld((was) => (was.key === key && was.pdf === pdf && JSON.stringify([...was.found]) === JSON.stringify([...found]) ? was : { key, pdf, found }));
    };
    if (!pdf) {
      const said = saidIn(root);
      if (said) put(said);
      return;
    }
    let live = true;
    saidBy(pdf).then((said) => live && put(said), () => live && put(nothing()));
    return () => void (live = false);
  }, [key, pdf, drawn, doc]);
  return held.key === key && held.pdf === pdf ? held.found : none;
}
