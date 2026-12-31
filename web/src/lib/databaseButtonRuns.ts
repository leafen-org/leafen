import { api } from "@/api";
import type { ContentGraph } from "@/contentGraph";
import type { InteractiveAutomationExecuteInput, InteractiveAutomationExecuteResponse } from "@/interactiveAutomationWire.generated";
import type { Session } from "@/types";
import type { ButtonPlace } from "./buttonsRefused";
import { runSayingShut } from "./heldThings";
import { graphDataSourceAuthorityPageId } from "./nativeGraphAuthority";

/** Where a database button's run goes: its row, and the page that holds the row's database. */
type Target = { pageId: string; dataSourceId: string; rowId: string; propertyId: string };

// By run, the latest of them: its answer, its undo and its redo go where it went, whatever page is open by then — a step
// of it may have opened another in place of its row's, or its row be drawn no more.
const targets = new Map<string, Target>();
const MOST_KEPT = 200;

export interface DatabaseButtonWays {
  /** Runs a row's database button on the server; once it ran, the page is read again. */
  runButton(rowId: string, propertyId: string, input: InteractiveAutomationExecuteInput, signal?: AbortSignal): Promise<InteractiveAutomationExecuteResponse>;
  /** The page its database is on, whose reader's refused buttons are asked (buttonsRefused.ts). */
  buttonPlace(rowId: string): ButtonPlace | null;
}

/** What runs a database's button from a page showing it, and has the page read again after. */
export function databaseButtonWays({ graph, pageId, session, rereadGraph }: {
  graph: ContentGraph; pageId: string | null; session: Session; rereadGraph?: (pageId: string) => Promise<unknown>;
}): DatabaseButtonWays {
  const place = (rowId: string) => {
    const row = graph.rows.find(({ id }) => id === rowId);
    const authorityPageId = row ? graphDataSourceAuthorityPageId(graph, pageId, row.dataSourceId) : null;
    return row && authorityPageId ? { pageId: authorityPageId, dataSourceId: row.dataSourceId } : null;
  };
  return {
    async runButton(rowId, propertyId, input, signal) {
      let target = targets.get(input.executionId);
      if (!target) {
        const at = place(rowId);
        if (!at) throw new Error("A database button runs on its row's page.");
        targets.set(input.executionId, target = { ...at, rowId, propertyId });
        if (targets.size > MOST_KEPT) targets.delete(targets.keys().next().value!);
      }
      const at = target, response = await runSayingShut(session, at.pageId, () => api.executeDatabaseButton(session, at, input, signal));
      if (pageId && rereadGraph) await rereadGraph(pageId);
      return response;
    },
    buttonPlace(rowId) {
      const at = place(rowId);
      return at && { session, pageId: at.pageId };
    },
  };
}
