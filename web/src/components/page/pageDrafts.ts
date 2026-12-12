import { useEffect, useSyncExternalStore } from "react";
import { phoneScreen, touchScreen } from "@/lib/screenKind";

// A page a touch screen wider than a phone's makes from the sidebar's
// "새 페이지" or "새로 › 페이지" opens as a draft: the page itself in the
// main room, its bar holding only ✕ — no path, share, ☆ or ⋯ yet. ✕ goes
// back to the page open before, and a draft left untouched leaves nothing
// (freshPages.ts). A pointer's screen and a phone open such a page as any
// page. Once another page opens, the draft is a page like any other. A
// draft that leaves nothing leaves no step in the tab's history either:
// neither the browser's way forward nor → leads to a page that is gone.

// `from`: the address the draft was opened from, which ✕ goes back to.
let draft: { id: string; shown: boolean; from: string } | null = null;
const listeners = new Set<() => void>();
const tell = () => listeners.forEach((listener) => listener());
const follow = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

/** Whether a page made now opens as a draft. */
export function newPageOpensAsDraft() {
  return touchScreen() && !phoneScreen();
}

/** Opens a page just made as a draft, from the address shown now. */
export function markPageDraft(pageId: string) {
  draft = { id: pageId, shown: false, from: `${window.location.pathname}${window.location.search}${window.location.hash}` };
  tell();
}

/** Ends a page's draft: its bar is the page's own from now on. Answers the address it was opened from. */
export function endPageDraft(pageId: string): string | undefined {
  if (draft?.id !== pageId) return undefined;
  const { from } = draft;
  draft = null;
  tell();
  return from;
}

/**
 * Whether the page open is a draft. Another page opened after the draft was
 * shown ends it; the page open before it, still drawn until the draft's
 * opens, doesn't.
 */
export function usePageDraft(pageId: string | undefined) {
  const id = useSyncExternalStore(follow, () => draft?.id, () => undefined);
  useEffect(() => {
    if (!draft || !pageId) return;
    if (draft.id === pageId) draft.shown = true;
    else if (draft.shown) { draft = null; tell(); }
  }, [pageId, id]);
  return Boolean(pageId && id === pageId);
}
