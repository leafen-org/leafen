import { pageSearchRank } from "@/lib/pageSearchRank";
import { foldSearchText } from "@/lib/textMatch";

/**
 * How well a place — the top of the reader's private pages or of a
 * teamspace — answers a page's move window search, lower first, by its name
 * as pages are ranked (pageSearchRank), folded as search folds it
 * (foldSearchText). A place answers only when its name holds every word
 * searched, the last as a word's start; a name holding some of them is no
 * answer. Before a search a place keeps `base`, its order.
 */
export function placeSearchScore(label: string, query: string, base: number) {
  if (!query) return base;
  const rank = pageSearchRank(foldSearchText(label), query);
  return rank <= ALL_WORDS_HELD ? rank : Number.POSITIVE_INFINITY;
}

/** pageSearchRank's worst rank for a name holding every word searched. */
const ALL_WORDS_HELD = 4;
