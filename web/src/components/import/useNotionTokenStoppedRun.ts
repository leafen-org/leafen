import { useEffect, useState } from "react";

import { api } from "../../api";
import { nativeNotionImportErrorCodes, type NativeNotionMigration } from "../../notionImportWire.generated";
import type { Session } from "../../types";

/**
 * The run Notion stopped by refusing its token, which the window come to for
 * a new token tries again once the new one is saved — the 완료됨 row's
 * "다른 토큰 사용" and a notice's link alike: the person changed the token
 * for that run, and the window once went on to choose roots for a new move
 * as though they had come to start one. The latest such run of
 * this workspace's moves from Notion; null while none, or not yet read.
 */
export function useNotionTokenStoppedRun({ active, session, workspaceId }: {
  /** Whether the window was come to for a new token. */
  active: boolean;
  session: Session;
  workspaceId: string;
}): NativeNotionMigration | null {
  const [stopped, setStopped] = useState<NativeNotionMigration | null>(null);
  useEffect(() => {
    setStopped(null);
    if (!active) return;
    const controller = new AbortController();
    const signal = controller.signal;
    void (async () => {
      const list = await api.notionMigrations(session, workspaceId, { signal });
      const failed = list.items.filter((migration) => !migration.source && migration.runState === "failed" && migration.importJobId)
        .sort((a, b) => b.updatedAt - a.updatedAt);
      for (const migration of failed) {
        const job = await api.notionImportJob(session, workspaceId, migration.importJobId, { signal });
        if (job.errorCode === nativeNotionImportErrorCodes.tokenRejected) {
          if (!signal.aborted) setStopped(migration);
          return;
        }
      }
    })().catch(() => undefined);
    return () => controller.abort();
  }, [active, session, workspaceId]);
  return stopped;
}
