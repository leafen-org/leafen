import { createContext, useContext } from "react";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { relationSession, relationWorkspace } from "@/components/database/relationPageOrder";
import { useRelationPagesNamed } from "@/components/database/relationPagesNamed";
import { useDataSourcePages } from "@/lib/dataSourcePages";
import type { Page } from "@/lib/types";

/**
 * The rows of the databases the screen around an automation or a button
 * holds, by database: a view's own and those its relations reach, or those of
 * the page a button is on. What sets a relation takes a database's pages from
 * here alone (useAutomationRelationPages), wherever it stands: a database the
 * screen doesn't hold — another page's, or a page's button with none beside
 * it — is read from the server, so no window of it opens empty for want of
 * someone handing it the rows (2026-12-23: a button's did, an automation's
 * not).
 */
export const AutomationRelationRowsContext = createContext<Readonly<Record<string, readonly Page[] | undefined>> | null>(null);

// A database's pages that may be picked, each list as the screen holds it
// gone over once: a list new at each drawing sorted and drew a window of
// 5,000 pages again at each move of the pointer (2026-11-22: 161 ms a row).
const offeredOf = new WeakMap<readonly Page[], readonly Page[]>();
export function automationOfferedPages(held: readonly Page[]): readonly Page[] {
  let offered = offeredOf.get(held);
  if (!offered) {
    offered = held.some((page) => page.inTrash || page.archivedAt) ? held.filter((page) => !page.inTrash && !page.archivedAt) : held;
    offeredOf.set(held, offered);
  }
  return offered;
}

/** A related database's pages, as its value window and a condition list them: undefined while they are read, or while they aren't `wanted`. */
export function useAutomationRelationPages(dataSourceId: string | undefined, wanted = true): readonly Page[] | undefined {
  const held = useContext(AutomationRelationRowsContext)?.[dataSourceId ?? ""];
  const session = useProductPagesSelect(relationSession), workspaceId = useProductPagesSelect(relationWorkspace);
  const read = useDataSourcePages(session, workspaceId, wanted && !held ? dataSourceId : undefined);
  return !wanted ? undefined : held ? automationOfferedPages(held) : read?.pages;
}

/**
 * The pages a relation's value names, wherever it is shown, each found by its
 * ID (useRelationPagesNamed): from the rows the screen holds, else read.
 */
export function useAutomationRelationPagesNamed(dataSourceId: string | undefined, ids: readonly string[]) {
  return useRelationPagesNamed(useContext(AutomationRelationRowsContext), dataSourceId, ids);
}
