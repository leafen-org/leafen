import { parseStored, personValue, storePersonValue } from "@/lib/browserStorage";
import { ROUTE_CHANGE_EVENT } from "@/lib/router";

/**
 * The panel kept open beside a page: a reload, another tab or the page's
 * address opened again shows the page with it again: one page at a
 * time — the last one whose "모든 토론" or "업데이트와 애널리틱스" opened docked
 * beside it — until it is closed there, or the page is left for another
 * within the app (below). Opening one beside another page takes its place.
 * An app beside the page, Leafen's own, is not kept: opening one lets the
 * kept panel go.
 */
export type KeptSidePanel = "discussions" | "updates";

const NAME = "pageSidePanel";

function keptPage(): { pageId: string; kind: KeptSidePanel } | null {
  const kept = parseStored(personValue(NAME));
  if (!kept || typeof kept !== "object") return null;
  const { pageId, kind } = kept as { pageId?: unknown; kind?: unknown };
  return typeof pageId === "string" && pageId && (kind === "discussions" || kind === "updates") ? { pageId, kind } : null;
}

/** The panel kept open beside the page, if it is the page kept. */
export function keptSidePanel(pageId: string): KeptSidePanel | null {
  const kept = keptPage();
  return kept?.pageId === pageId ? kept.kind : null;
}

/** Keeps the panel open beside the page, in place of any kept before. */
export function keepSidePanel(pageId: string, kind: KeptSidePanel) {
  storePersonValue(NAME, JSON.stringify({ pageId, kind }));
}

/** Lets the page's kept panel go, as it closes there; another page's stays. */
export function forgetSidePanel(pageId: string) {
  if (keptSidePanel(pageId)) storePersonValue(NAME, null);
}

/*
 * The page kept left for another within this tab — a link, the sidebar, the
 * path, the way back or forward — lets its panel go: coming back to it, by
 * the way back too, shows the page alone. A side peek over it, or a block of
 * it opened, keeps the page shown.
 */
if (typeof window !== "undefined") {
  let shown = window.location.href;
  const moved = () => {
    const before = shown;
    shown = window.location.href;
    const kept = keptPage();
    if (kept && before.includes(kept.pageId) && !shown.includes(kept.pageId)) storePersonValue(NAME, null);
  };
  window.addEventListener(ROUTE_CHANGE_EVENT, moved);
  window.addEventListener("popstate", moved);
}
