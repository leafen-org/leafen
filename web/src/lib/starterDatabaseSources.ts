import { useCallback, useMemo } from "react";
import { api } from "@/api";
import type { DatabaseContainerPickerResponse } from "@/lib/databaseContainerPicker";
import type { Session } from "@/types";

/**
 * The lists of sources to build something on leave the workspace's People
 * out — the sources asked for as those rows may be added to
 * (database_added_rows.go) — as Notion's do: a new database's starter
 * windows (seen 2026-12-04 in Chrome, in a workspace of one person and one
 * of two: neither lists People, nor finds it by its name), the sidebar's
 * "데이터베이스 보기" (and a view section's "출처", the same picker), and a
 * dashboard's "기존 데이터 소스 연결하기" for a widget (seen 2026-12-04 in
 * Chrome at 1440, its Business-trial owner, in two tabs at two times:
 * neither lists People, and "People", "peo" find nothing), and "데이터 소스
 * 관리" › "기존 데이터 소스 연결하기" — a new view's sources — (seen
 * 2026-12-04 in Chrome at 1586, a Business-trial member, in two tabs at two
 * times: "People", "peop" find nothing), and a new database's start panel —
 * "/표 보기"'s and a new chart's "기존 데이터 소스 연결하기", whose source
 * takes the new database's place (seen 2026-12-08 in Chrome at 1440 dpr 1,
 * a Business-trial member, in two tabs at two times: "People" finds nothing
 * there); while a linked view's — its "데이터 소스 연결" — a relation's and a
 * view's own "데이터베이스" lists offer it. A new workspace's lists otherwise
 * offered People alone, and a person who took it got a view, a section or a
 * widget of a list they could add nothing to.
 */
export const SOURCES_TO_BUILD_ON = { addsRows: true } as const;

/**
 * The existing data sources a new database's starter window offers under
 * "↗ 기존 데이터 소스" — the sidebar's "+" window and an empty page's
 * "데이터베이스" — four at first, twenty-five for a search or a page after
 * them, sources to build on (SOURCES_TO_BUILD_ON).
 */
export function useStarterDatabaseSources(session: Session | null | undefined, workspaceId: string | undefined) {
  return useCallback((query: string, cursor: string | undefined, signal: AbortSignal): Promise<DatabaseContainerPickerResponse> =>
    session && workspaceId
      ? api.databaseContainerSources(session, workspaceId, query, { cursor, limit: cursor || query ? 25 : 4, signal, ...SOURCES_TO_BUILD_ON })
      : Promise.resolve({ items: [] }), [session, workspaceId]);
}

/**
 * The sources a new database's start panel lists (DatabaseStartPanel), four
 * at first, twenty-five for a search or a page after them: those to build
 * on for a database just made (SOURCES_TO_BUILD_ON), every source to read
 * for a linked view waiting for its own.
 */
export function useDatabaseStartSources(session: Session, workspaceId: string | undefined) {
  return useMemo(() => {
    const load = (toBuildOn: boolean) => (query: string, cursor: string | undefined, signal: AbortSignal, limit?: number,
      first?: readonly string[], leadsHeld?: boolean): Promise<DatabaseContainerPickerResponse> => workspaceId
      ? api.databaseContainerSources(session, workspaceId, query, {
        cursor, limit: limit ?? (cursor || query ? 25 : 4), signal, first, leadsHeld, ...(toBuildOn ? SOURCES_TO_BUILD_ON : {}) })
      : Promise.resolve({ items: [] });
    return { loadDatabaseSources: load(false), loadSourcesToBuildOn: load(true) };
  }, [session, workspaceId]);
}
