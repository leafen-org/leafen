import { foldSearchText, type CanonicalTextRange } from "@/lib/textMatch";
import { SEARCH_WORD } from "./searchModel";

/**
 * Where a result's texts hold the query's words of Korean by their
 * morphemes, as the server reads them (workspaceSearchForms): for each such
 * word of the query, folded, each word of Korean of the texts holding some of
 * its morphemes, as written, and its stretches marked, in characters — "벌꿀"
 * whole for "꿀벌", "[벌]고" for "벌꿀". The
 * window reads no morphemes itself: a dictionary of them is the server's.
 */
export type SearchForms = Record<string, Record<string, [number, number][]>>;

const KOREAN_WORD = /\p{Script=Hangul}+/gu;
const WORD_PART = /\p{N}+|[\p{L}\p{M}]+/gu;

/** Where a text holds the query's words of Korean by their morphemes, as `forms` gives them. */
export function searchFormRanges(text: string, query: string, forms?: SearchForms): CanonicalTextRange[] {
  if (!forms || !text) return [];
  const words = new Set<string>();
  for (const word of query.replace(/["“”]/gu, " ").normalize("NFC").match(SEARCH_WORD) ?? []) {
    words.add(foldSearchText(word));
    for (const part of word.match(WORD_PART) ?? []) words.add(foldSearchText(part));
  }
  const ranges: CanonicalTextRange[] = [];
  for (const word of words) {
    const marks = forms[word];
    if (!marks) continue;
    for (const match of text.matchAll(KOREAN_WORD)) {
      for (const [start, end] of marks[match[0]] ?? []) ranges.push({ start: match.index + start, end: match.index + end });
    }
  }
  return ranges;
}

/** Two answers' forms as one: a result's and its highlights'. */
export function mergeSearchForms(first?: SearchForms, second?: SearchForms): SearchForms | undefined {
  if (!first || !second) return first ?? second;
  const merged: SearchForms = { ...first };
  for (const [word, marks] of Object.entries(second)) merged[word] = { ...merged[word], ...marks };
  return merged;
}
