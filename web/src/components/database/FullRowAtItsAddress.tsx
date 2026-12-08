import { useEffect, useState } from "react";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { pageHref } from "@/lib/navigation";
import { handRowPageOver } from "@/lib/rowPageHandoff";
import { readRowPageWithKept } from "@/lib/rowValuesKept";
import { replaceRoute } from "@/lib/router";
import type { Session } from "@/types";
import { useRowLeftToItsView, useViewsOfPageShown } from "./databaseRowOpeners";

/**
 * A database's page opened whole over its database's page (`?p=<it>&pm=f`,
 * as search, the trash, backlinks and the library open one) that no view
 * there opens — a page of its database's other source, the view shown being
 * of another — opens at its own address instead, as Notion's search opens a
 * database's page (seen 2026-11-11), the page read here handed over so it
 * draws at once (rowPageHandoff.ts). It waits for the page's views to come,
 * which open their own source's pages themselves.
 */
export function FullRowAtItsAddress({ session, rowId, openPageId }: { session: Session; rowId: string; openPageId: string }) {
  const viewsShown = useViewsOfPageShown(openPageId);
  const [read, setRead] = useState<DatabaseRowPageSnapshot | null>(null);
  useEffect(() => {
    if (!viewsShown) return;
    const controller = new AbortController();
    void readRowPageWithKept(session, rowId, { signal: controller.signal })
      .then((snapshot) => { if (!controller.signal.aborted) setRead(snapshot); })
      .catch(() => undefined);
    return () => controller.abort();
  }, [rowId, session, viewsShown]);
  const row = read?.row.id === rowId && !read.template ? read : null;
  const underItsView = useRowLeftToItsView(openPageId, row?.row);
  useEffect(() => {
    if (!row || underItsView) return;
    handRowPageOver(row);
    replaceRoute(`${pageHref(row.row.id)}${window.location.hash}`);
  }, [row, underItsView]);
  return null;
}
