import type { Session } from "./types";
import { notePageDeletedHere } from "./lib/pagesDeletedHere";
import {
  pagePermanentDeleteOperations,
  type DeletedPageRecoverResponse,
  type DeletedPagesResponse,
  type PageDeletedPagePurgeInput,
  type PagePermanentDeleteInput,
  type PagePermanentDeleteResponse,
  type TrashEmptyInput,
  type TrashEmptyResponse,
  type TrashLegalHolds,
} from "./pagePermanentDeleteWire.generated";

/** The pages and databases (by block) a trashed page's band asks a legal hold of. */
export type TrashLegalHoldsAsked = { pageIds?: readonly string[]; databaseIds?: readonly string[] };

function trashLegalHoldsQuery(asked?: TrashLegalHoldsAsked) {
  const query = new URLSearchParams();
  for (const id of asked?.pageIds ?? []) query.append("pageId", id);
  for (const id of asked?.databaseIds ?? []) query.append("databaseId", id);
  const text = query.toString();
  return text ? `?${text}` : "";
}

type JsonRequest = <T>(
  path: string,
  init?: RequestInit,
  session?: Session | null,
) => Promise<T>;

export function createTrashApi(request: JsonRequest) {
  const deletedPagePath = (operation: { path: string }, workspaceId: string, pageId = "") => operation.path
    .replace("{workspaceId}", encodeURIComponent(workspaceId))
    .replace("{pageId}", encodeURIComponent(pageId));
  return {
    listDeletedPages: (session: Session, workspaceId: string, cursor: string, signal?: AbortSignal) => request<DeletedPagesResponse>(
      deletedPagePath(pagePermanentDeleteOperations.listDeletedPages, workspaceId)
        + (cursor ? `?cursor=${encodeURIComponent(cursor)}` : ""),
      { signal },
      session,
    ),
    recoverDeletedPage: (session: Session, workspaceId: string, pageId: string) => request<DeletedPageRecoverResponse>(
      deletedPagePath(pagePermanentDeleteOperations.recoverDeletedPage, workspaceId, pageId),
      { method: pagePermanentDeleteOperations.recoverDeletedPage.method, body: "{}" },
      session,
    ),
    purgeDeletedPage: (session: Session, workspaceId: string, pageId: string, input: PageDeletedPagePurgeInput) => request<void>(
      deletedPagePath(pagePermanentDeleteOperations.purgeDeletedPage, workspaceId, pageId),
      { method: pagePermanentDeleteOperations.purgeDeletedPage.method, body: JSON.stringify(input) },
      session,
    ),
    deletePagePermanently: (
      session: Session,
      pageId: string,
      input: PagePermanentDeleteInput,
      signal?: AbortSignal,
    ) => request<PagePermanentDeleteResponse>(
      pagePermanentDeleteOperations.deletePagePermanently.path.replace(
        "{pageId}",
        encodeURIComponent(pageId),
      ),
      {
        method: pagePermanentDeleteOperations.deletePagePermanently.method,
        body: JSON.stringify(input),
        signal,
      },
      session,
    ).then((answer) => {
      notePageDeletedHere(session.user.id, pageId);
      return answer;
    }),
    /** Of the whole trash, or of the pages and databases asked alone (a band's own). */
    readTrashLegalHolds: (session: Session, workspaceId: string, signal?: AbortSignal, asked?: TrashLegalHoldsAsked) => request<TrashLegalHolds>(
      deletedPagePath(pagePermanentDeleteOperations.readTrashLegalHolds, workspaceId) + trashLegalHoldsQuery(asked), { signal }, session,
    ),
    emptyTrash: (
      session: Session,
      workspaceId: string,
      input: TrashEmptyInput,
      signal?: AbortSignal,
    ) => request<TrashEmptyResponse>(
      pagePermanentDeleteOperations.emptyTrash.path.replace(
        "{workspaceId}",
        encodeURIComponent(workspaceId),
      ),
      {
        method: pagePermanentDeleteOperations.emptyTrash.method,
        body: JSON.stringify(input),
        signal,
      },
      session,
    ),
  };
}
