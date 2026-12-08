import { request } from "./apiTransport";
import type { DatabaseContainerPickerResponse } from "./lib/databaseContainerPicker";
import { guestWorkspace } from "./lib/guestWorkspaces";
import type { Session } from "./types";

/**
 * The databases a page, a block or a relation can link to; a guest's
 * workspace lists none (guestWorkspaces). The server orders them: those the
 * reader visited, on this device or another, lead — not what this browser
 * alone opened (internal/app/database_container_picker_order.go).
 *
 * `leadsHeld`: unsearched, those held in the bodies of the pages the reader
 * visited lead before them, the latest visited page's first, as Notion's
 * lists of sources to link or relate to put the databases of the pages
 * recently opened first while nothing is searched (seen 2026-12-08 in
 * Chrome, untitled databases no search finds leading, in two tabs at
 * different times: "관계형 대상" and every "기존 데이터 소스 연결하기" — a
 * new database's, "데이터 소스 관리"'s, a dashboard widget's, a layout
 * tab's "+"; once: a view's "데이터베이스"); a waiting view's "새
 * 데이터베이스" and a new database's starter windows don't. Here those visits are the
 * reader's on any device, as every visit-led list's are.
 */
export function createDatabaseContainersApi() {
  return {
    databaseContainerSources: (
      session: Session,
      workspaceId: string,
      queryValue: string,
      // `first`: sources to list before the rest, as a block's own under "추천"; `addsRows`: only those rows may be added to (no People), as a new database's starter asks;
      // `leadsHeld`: unsearched, those held in the pages the reader visited lead (above).
      options: { cursor?: string; limit?: number; signal?: AbortSignal; first?: readonly string[]; addsRows?: boolean; leadsHeld?: boolean } = {},
    ): Promise<DatabaseContainerPickerResponse> => {
      if (guestWorkspace(workspaceId)) return Promise.resolve({ items: [] });
      const query = new URLSearchParams({
        q: queryValue,
        limit: String(options.limit ?? 25), ...(options.addsRows ? { adds: "rows" } : {}), ...(options.leadsHeld ? { lead: "held" } : {}),
      });
      if (options.cursor) query.set("cursor", options.cursor);
      if (options.first?.length) query.set("first", options.first.join(","));
      return request<DatabaseContainerPickerResponse>(
        `/workspaces/${encodeURIComponent(workspaceId)}/database-containers?${query}`,
        { signal: options.signal },
        session,
      );
    },
  };
}
