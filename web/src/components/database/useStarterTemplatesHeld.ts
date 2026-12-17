import { useEffect, useState } from "react";
import { useProductPages } from "@/components/product/productPagesContext";
import { readDatabaseStarterTeamspaceUsed, readDatabaseStarterUsed } from "@/databaseStarterApi";
import type { AddPagePlace } from "@/components/sidebar/addPageWindowStore";

const none: ReadonlySet<string> = new Set();

/**
 * The templates already held where a window's new database goes, which its
 * gallery lists last (heldTemplatesLast): a teamspace's top as its place is
 * chosen (database_starter_origin.go), read again for another; the page it
 * goes into (`inPage`, its databases and full-page database sub-pages) when
 * there is no place. The private pages keep the templates' own order.
 * Null while it is read, so the templates never move under the pointer;
 * none when it can't be read.
 */
export function useStarterTemplatesHeldAt(place: AddPagePlace | null, inPage?: string): ReadonlySet<string> | null {
  const productPages = useProductPages();
  const session = productPages?.session, workspaceId = productPages?.workspaceId;
  const teamspaceId = place?.kind === "teamspace" ? place.teamspaceId : "";
  const pageId = place ? "" : inPage ?? "";
  const where = !session || !workspaceId ? "" : teamspaceId ? "teamspace:" + teamspaceId : pageId ? "page:" + pageId : "";
  const [held, setHeld] = useState<{ where: string; templates: ReadonlySet<string> } | null>(null);
  useEffect(() => {
    if (!where || !session || !workspaceId) return;
    const controller = new AbortController();
    (teamspaceId ? readDatabaseStarterTeamspaceUsed(session, workspaceId, teamspaceId, controller.signal)
      : readDatabaseStarterUsed(session, pageId, controller.signal))
      .then(({ templates }) => setHeld({ where, templates: new Set(templates) }))
      .catch(() => { if (!controller.signal.aborted) setHeld({ where, templates: none }); });
    return () => controller.abort();
  }, [where, session, workspaceId, teamspaceId, pageId]);
  if (!where) return none;
  return held?.where === where ? held.templates : null;
}
