import { request } from "@/apiTransport";
import { databaseStarterOperations, type DatabaseStarterApplyInput, type DatabaseStarterSourceViewsResponse, type DatabaseStarterApplyResponse, type DatabaseStarterUsedResponse } from "@/databaseStarterWire.generated";
import type { Session } from "@/types";
import { noteStarterBandMade } from "@/lib/databaseStarterBand";
import { viewsRead } from "@/lib/viewConfigRead";

export function applyDatabaseStarter(session: Session, pageId: string, input: DatabaseStarterApplyInput, signal?: AbortSignal) {
  // The band a template's database comes with shows on this visit to it (databaseStarterBand.ts).
  noteStarterBandMade(pageId);
  return request<DatabaseStarterApplyResponse>(databaseStarterOperations.apply.path.replace("{pageId}", encodeURIComponent(pageId)),
    { method: databaseStarterOperations.apply.method, body: JSON.stringify(input), signal }, session);
}

export function readDatabaseStarterSourceViews(session: Session, containerId: string, dataSourceId: string, cursor: string | undefined, signal: AbortSignal) {
  const query = new URLSearchParams({ dataSourceId });
  if (cursor) query.set("cursor", cursor);
  // Each view's settings as this app reads them, whoever wrote them (viewConfigRead).
  return request<DatabaseStarterSourceViewsResponse>(databaseStarterOperations.sourceViews.path.replace("{containerId}", encodeURIComponent(containerId)) + "?" + query,
    { signal }, session).then((answer) => ({ ...answer, views: viewsRead(answer.views) }));
}

/** The templates the page holding a new database already shows (database_starter_origin.go). */
export function readDatabaseStarterUsed(session: Session, pageId: string, signal: AbortSignal) {
  return request<DatabaseStarterUsedResponse>(databaseStarterOperations.used.path.replace("{pageId}", encodeURIComponent(pageId)), { signal }, session);
}

/** The templates a teamspace's top already holds, which the add window lists last when it adds there (database_starter_origin.go). */
export function readDatabaseStarterTeamspaceUsed(session: Session, workspaceId: string, teamspaceId: string, signal: AbortSignal) {
  return request<DatabaseStarterUsedResponse>(databaseStarterOperations.teamspaceUsed.path.replace("{workspaceId}", encodeURIComponent(workspaceId))
    .replace("{teamspaceId}", encodeURIComponent(teamspaceId)), { signal }, session);
}
