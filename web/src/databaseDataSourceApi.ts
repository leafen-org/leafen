import type { Session } from "./types";
import {
  databaseDataSourceOperations,
  type DatabaseDataSourceMoveBackRequest,
  type DatabaseDataSourceMoveRequest,
  type DatabaseDataSourceResponse,
} from "./databaseDataSourceWire.generated";

// The Manage data sources menu moves an own data source to another database
// or into trash through the server owners the public API shares.

type JsonRequest = <T>(
  path: string,
  init?: RequestInit,
  session?: Session | null,
) => Promise<T>;

function dataSourcePath(path: string, pageId: string, dataSourceId: string) {
  return path
    .replace("{pageId}", encodeURIComponent(pageId))
    .replace("{dataSourceId}", encodeURIComponent(dataSourceId));
}

/** A window of a database's pages by name and icon (internal/app/data_source_page_names.go). */
export type DataSourcePageNamesResponse = {
  pages: { id: string; title: string; icon?: string; iconType?: string; hasContent?: boolean; updatedAt: string; archived?: boolean }[];
  /** The database is closed to the reader: the pages are those of it shared with them by themselves, archived ones too. */
  alone?: boolean;
  /** Those of the pages asked for by ID that are there and out of the reader's sight. */
  unseen?: string[];
  /** What the database calls a page of it without a title. */
  untitledRowName?: string;
  nextCursor?: string;
};

export function createDatabaseDataSourceApi(request: JsonRequest) {
  return {
    /** A database's pages by name, the last edited first, a window at a time; or those alone that `ids` name, archived ones and those in the trash too. */
    dataSourcePageNames: (
      session: Session, dataSourceId: string, options: { limit?: number; cursor?: string; ids?: readonly string[]; signal?: AbortSignal } = {},
    ) => {
      const query = new URLSearchParams();
      if (options.ids) query.set("ids", options.ids.join(","));
      if (options.limit) query.set("limit", String(options.limit));
      if (options.cursor) query.set("cursor", options.cursor);
      return request<DataSourcePageNamesResponse>(`/data-sources/${encodeURIComponent(dataSourceId)}/page-names?${query}`, { signal: options.signal }, session);
    },
    moveDatabaseDataSource: (
      session: Session, pageId: string, dataSourceId: string, target: DatabaseDataSourceMoveRequest,
    ) => (
      request<DatabaseDataSourceResponse>(
        dataSourcePath(databaseDataSourceOperations.move.path, pageId, dataSourceId),
        { method: databaseDataSourceOperations.move.method, body: JSON.stringify(target) },
        session,
      )
    ),
    // Undoes a move of the source alone, back to a database on this page.
    moveDatabaseDataSourceBack: (
      session: Session, pageId: string, dataSourceId: string, back: DatabaseDataSourceMoveBackRequest,
    ) => (
      request<DatabaseDataSourceResponse>(
        dataSourcePath(databaseDataSourceOperations.moveBack.path, pageId, dataSourceId),
        { method: databaseDataSourceOperations.moveBack.method, body: JSON.stringify(back) },
        session,
      )
    ),
    trashDatabaseDataSource: (session: Session, pageId: string, dataSourceId: string) => (
      request<DatabaseDataSourceResponse>(
        dataSourcePath(databaseDataSourceOperations.trash.path, pageId, dataSourceId),
        { method: databaseDataSourceOperations.trash.method },
        session,
      )
    ),
    restoreDatabaseDataSource: (session: Session, pageId: string, dataSourceId: string) => (
      request<DatabaseDataSourceResponse>(
        dataSourcePath(databaseDataSourceOperations.restore.path, pageId, dataSourceId),
        { method: databaseDataSourceOperations.restore.method },
        session,
      )
    ),
  };
}
