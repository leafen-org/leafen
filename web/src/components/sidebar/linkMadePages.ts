import { useSyncExternalStore } from "react";

/**
 * The pages made with each page link row's "+" since this tab opened, listed
 * under that row from the press. Such a page is made
 * in the linked page, where "추가 대상" says it goes, so the row lists it only
 * while this tab lives.
 */
export type LinkMadePage = { key: number; pageId: string | null };

const NONE: readonly LinkMadePage[] = [];
const made = new Map<string, readonly LinkMadePage[]>();
const listeners = new Set<() => void>();
let count = 0;

function put(linkBlockId: string, next: readonly LinkMadePage[]) {
  made.set(linkBlockId, next);
  for (const listener of [...listeners]) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function useLinkMadePages(linkBlockId: string) {
  return useSyncExternalStore(subscribe, () => made.get(linkBlockId) ?? NONE);
}

/**
 * A page being made from a press: its line stands with no page yet until the
 * returned call names it, or takes the line back with null.
 */
export function beginLinkMadePage(linkBlockId: string) {
  const key = ++count;
  put(linkBlockId, [...(made.get(linkBlockId) ?? NONE), { key, pageId: null }]);
  return (pageId: string | null) => put(linkBlockId, (made.get(linkBlockId) ?? NONE).flatMap((page) => (
    page.key !== key ? [page] : pageId ? [{ key, pageId }] : []
  )));
}
