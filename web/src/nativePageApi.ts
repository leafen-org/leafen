import type { request as apiRequest } from "./apiTransport";
import type { Page, Session } from "./types";
import { workspaceMembershipOperations, type PageCreateInput, type PageCreateResponse } from "./workspaceMembershipWire.generated";
import type { PageMetadataInput, PageMetadataResponse } from "./workspaceSearchWire.generated";

/** Thin page read/create/metadata/body adapters; their native owners decide access. */
export function createNativePageApi(request: typeof apiRequest) {
  const pageCreateOperation = workspaceMembershipOperations.createPage;
  return {
    /** Current page metadata from the native page authority. */
    // Asked for a database of it shared on its own, a page closed to its reader reads as that database's place (database_share_access.go).
    // To open it, `underMove`, it reads while its blocks are on their way too (lib/blocksMoving.ts).
    readPage: (session: Session, pageId: string, signal?: AbortSignal, database?: string, underMove = false) => {
      const asked = new URLSearchParams({ ...(database ? { database } : {}), ...(underMove ? { under: "moving" } : {}) });
      return request<Page>(`/pages/${encodeURIComponent(pageId)}${asked.size ? `?${asked}` : ""}`, { signal }, session);
    },
    createPage: (
      session: Session,
      input: PageCreateInput,
      signal?: AbortSignal,
    ) => request<PageCreateResponse>(
      pageCreateOperation.path,
      {
        method: pageCreateOperation.method,
        body: JSON.stringify(input),
        signal,
      },
      session,
    ),
    updatePageMetadata: (
      session: Session,
      pageId: string,
      input: PageMetadataInput,
      signal?: AbortSignal,
    ) => request<PageMetadataResponse>(
      `/pages/${encodeURIComponent(pageId)}/metadata`,
      { method: "PATCH", body: JSON.stringify(input), signal },
      session,
    ),
    updatePage: (session: Session, pageId: string, content: string, mutationId: string, baseCursor: number,
      signal?: AbortSignal) => request<{ page: Page; receipt: { mutationId: string; cursor: number; duplicate: boolean } }>(
      `/pages/${encodeURIComponent(pageId)}`,
      { method: "PATCH", body: JSON.stringify({ content, mutationId, baseCursor }), signal },
      session,
    ),
  };
}
