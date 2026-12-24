import { pageIdFromPageHref } from "@/lib/pageLinks";
import { peekedPageId } from "@/lib/pagePeek";
import type { Page } from "../../types";
import type { SearchHit } from "./searchModel";

// A link to a page of this server, put in the search window, finds that page
// alone, as pasting it into a page makes a mention of it: the words its
// address is made of are none a person looks for. The server finds it as it
// finds any result, so one the reader may not see, or that is in the trash,
// answers what a link to no page does (workspace_search_page_link.go).

/**
 * The page a search's words name when they are its link and nothing more —
 * at any of this server's addresses, at a block of it too; one opened over
 * another page (`?p=`) by itself — or null for a search by words.
 */
export function searchedPageLink(query: string): string | null {
  if (!/^(?:https?|leafen):\/\/\S+$/iu.test(query)) return null;
  const pageId = pageIdFromPageHref(query);
  return pageId && (peekedPageId(new URL(query).searchParams.get("p")) || pageId);
}

/** The page a link names, of those the search may show, before the server's answer. */
export function linkedPageHits(pages: readonly Page[], pageId: string): SearchHit[] {
  const page = pages.find((listed) => listed.id === pageId);
  return page ? [{ match: "title", page, preview: "", score: 0 }] : [];
}

/** The filters as parameters, with the page a link names. */
export function withPageLink(params: Record<string, string>, pageId: string | null): Record<string, string> {
  return pageId ? { ...params, page: pageId } : params;
}
