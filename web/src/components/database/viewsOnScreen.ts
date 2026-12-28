import { useEffect } from "react";
import { databaseViewChoices } from "@/lib/databaseViewChoice";
import { workspaceExportBounds, type WorkspaceExportOwnView, type WorkspaceExportViews } from "@/workspaceExportWire.generated";
import type { OwnQuery } from "./databasePersonalQuery";
import { ownQueriesKept } from "./databasePersonalQueryStore";

// What this person's screen shows of the workspace's databases that the
// server doesn't keep: the view picked of each, and the filters, sorts and
// search that are theirs alone. An export of the current views takes them
// (workspaceExportService.ts), or its file held the first view's rows and
// properties, whatever the screen showed.

type ViewOnScreen = { viewId: string; own?: OwnQuery; search: string };

// The databases drawn in this window now, the last drawn last: what they show
// stands before what the browser keeps, as a view a link opens is kept
// nowhere, nor a search.
const drawn = new Map<symbol, ViewOnScreen & { blockId?: string }>();

/** Notes the view a database draws, while it draws it; a dashboard's widget (no `blockId`) is no choice of its block's view. */
export function useViewOnScreen({ blockId, viewId, own, search, off }: ViewOnScreen & { blockId?: string; off: boolean }) {
  useEffect(() => {
    if (off) return;
    const place = Symbol(viewId);
    drawn.set(place, { blockId, viewId, own, search });
    return () => { drawn.delete(place); };
  }, [blockId, off, own, search, viewId]);
}

/**
 * The views an export of the current views goes out by: those on screen, then
 * those this person last picked or changed in this browser, the latest kept
 * where they are more than an export names. Undefined with none.
 */
export function viewsOnScreen(userId: string | undefined): WorkspaceExportViews | undefined {
  const chosen = new Map(Object.entries(databaseViewChoices(userId)));
  const own = new Map<string, WorkspaceExportOwnView>(Object.entries(ownQueriesKept(userId)));
  for (const shown of drawn.values()) {
    if (shown.blockId) {
      chosen.delete(shown.blockId);
      chosen.set(shown.blockId, shown.viewId);
    }
    const search = shown.search.trim(), changed = { ...shown.own, ...(search ? { search } : {}) };
    own.delete(shown.viewId);
    if (Object.keys(changed).length) own.set(shown.viewId, changed);
  }
  const { chosenViews, ownViews, ownViewBytes } = workspaceExportBounds;
  const latest = [...own].slice(-ownViews), encoder = new TextEncoder();
  let bytes = latest.reduce((sum, [, view]) => sum + encoder.encode(JSON.stringify(view)).length, 0);
  while (bytes > ownViewBytes && latest.length > 1) bytes -= encoder.encode(JSON.stringify(latest.shift()![1])).length;
  const views: WorkspaceExportViews = {
    ...(chosen.size ? { chosen: Object.fromEntries([...chosen].slice(-chosenViews)) } : {}),
    ...(latest.length ? { own: Object.fromEntries(latest) } : {}),
  };
  return Object.keys(views).length ? views : undefined;
}
