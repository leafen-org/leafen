import { useEffect, useState } from "react";

import { api } from "../../api";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import type { NativeNotionMigration } from "../../notionImportWire.generated";
import type { Session } from "../../types";
import { notionMigrationGoing } from "./useNotionMigrationDraft";

// How often the roots' step looks again for a move an agent starts meanwhile.
const lookMs = 5000;

const rootKey = (id: string) => id.replaceAll("-", "").toLowerCase();

/** Whether a page or database is one of a move's roots. */
export function notionMigrationHasRoot(migration: NativeNotionMigration | null, rootId: string): boolean {
  return Boolean(migration?.roots.some((root) => rootKey(root.id) === rootKey(rootId)));
}

/** A move's roots by name, as the list names them. */
export function notionMigrationRootNames(migration: NativeNotionMigration): string {
  return migration.roots.map((root) => root.title || untitledPageDisplayTitle(root.kind)).join(", ");
}

/**
 * What the roots' step says of the roots it offers: those moved before, and
 * the move an agent has going — scanning, planning or running — which can
 * start while the person chooses here, an agent having waited for the token
 * they saved in this window. Read as the step opens and now and then while
 * the tab shows.
 */
export function useNotionRootsMoved({ active, session, workspaceId }: {
  /** Whether the roots' step shows. */
  active: boolean;
  session: Session;
  workspaceId: string;
}): { agentMove: NativeNotionMigration | null; movedOf(rootId: string): NativeNotionMigration | undefined } {
  const [moves, setMoves] = useState<NativeNotionMigration[]>([]);
  useEffect(() => {
    if (!active) return undefined;
    const controller = new AbortController();
    const read = () => void api.notionMigrations(session, workspaceId, { signal: controller.signal })
      .then((list) => { if (!controller.signal.aborted) setMoves(list.items.filter((item) => !item.source)); })
      .catch(() => undefined);
    read();
    const timer = window.setInterval(() => { if (document.visibilityState === "visible") read(); }, lookMs);
    return () => {
      window.clearInterval(timer);
      controller.abort();
    };
  }, [active, session, workspaceId]);
  return {
    agentMove: moves.find((migration) => migration.agentHandoff && notionMigrationGoing(migration)) ?? null,
    movedOf: (rootId) => moves.find((migration) => (migration.everDone || migration.runState === "done") && notionMigrationHasRoot(migration, rootId)),
  };
}
