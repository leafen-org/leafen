import { api } from "@/api";
import {
  mcpConnectionListBounds,
  type MCPConnectionListApp,
  type MCPConnectionListItem,
  type MCPConnectionListKeyDays,
  type MCPConnectionListResponse,
} from "@/mcpConnectionListWire.generated";
import type { Session } from "@/types";

export type MCPConnectionListContext = {
  session: Session;
  sessionIdentity: string;
  requestGeneration: number;
  signal: AbortSignal;
  current: () => {
    sessionIdentity: string;
    userId: string;
    requestGeneration: number;
  };
};

export type MCPConnectionListSnapshot = {
  authorityRevision: number;
  connections: MCPConnectionListItem[];
  // The person's connections that count toward the limit, in every workspace.
  activeConnections: number;
  connectionLimit: number;
  /** The days organizations hold the person's keys to, by workspace (lib/heldKeyDays). */
  keyDays: MCPConnectionListKeyDays[];
  /** The installed apps the person lets work as them, apart from the connections above. */
  apps: MCPConnectionListApp[];
};

// One whose key ran out stays listed until its person disconnects it.
const statuses = new Set(["active", "expired", "revoked"]);
// A connection carries one scope: "mcp" for an agent, or the content-access
// scope an app's OAuth grant was given. The server sends exactly one of these.
const connectionScopes = new Set(["mcp", "read", "content", "structure", "admin"]);
// Each says its kind: an agent connection, an MCP token or an app's grant.
const connectionKinds = new Set(["agent", "token", "app"]);

function abortRead(message: string): never {
  throw new DOMException(message, "AbortError");
}

function isCurrentMCPConnectionList(context: MCPConnectionListContext) {
  const current = context.current();
  return !context.signal.aborted
    && current.sessionIdentity === context.sessionIdentity
    && current.userId === context.session.user.id
    && current.requestGeneration === context.requestGeneration;
}

function assertCurrent(context: MCPConnectionListContext) {
  if (!isCurrentMCPConnectionList(context)) {
    throw context.signal.reason ?? abortRead("MCP connection-list context changed.");
  }
}

function validateConnection(item: MCPConnectionListItem, seenIds: Set<string>) {
  if (
    !item || typeof item !== "object"
    || typeof item.id !== "string" || !item.id || seenIds.has(item.id)
    || typeof item.clientId !== "string" || !item.clientId
    || typeof item.clientName !== "string" || !item.clientName
    || !connectionKinds.has(item.kind)
    || typeof item.resource !== "string"
    || !Array.isArray(item.scopes) || item.scopes.length !== 1 || !connectionScopes.has(item.scopes[0])
    // None for an agent of someone in no workspace, who uses the messenger, the drive and the apps, and for a token whose workspace is lost.
    || !Array.isArray(item.workspaceIds)
    || new Set(item.workspaceIds).size !== item.workspaceIds.length
    || item.workspaceIds.some((workspaceId) => typeof workspaceId !== "string" || !workspaceId)
    || !statuses.has(item.status)
    || !Number.isSafeInteger(item.createdAt) || item.createdAt <= 0
    || (item.expiresAt !== null && (!Number.isSafeInteger(item.expiresAt) || item.expiresAt <= 0))
    || (item.revokedAt !== null && (!Number.isSafeInteger(item.revokedAt) || item.revokedAt <= 0))
  ) throw new Error("Invalid MCP connection-list response.");
  seenIds.add(item.id);
}

// An app may read, or read and change, in each service it names.
const appMays = new Set(["read", "change"]);

function validateApp(app: MCPConnectionListApp, seenIds: Set<string>) {
  if (
    !app || typeof app !== "object"
    || typeof app.id !== "string" || !app.id || seenIds.has(app.id)
    || typeof app.appId !== "string" || !app.appId.startsWith("app:")
    || typeof app.name !== "string" || !app.name
    || !Array.isArray(app.uses) || app.uses.some((use) => !use || typeof use.service !== "string" || !use.service
      || typeof use.title !== "string" || !appMays.has(use.may))
    || !Number.isSafeInteger(app.allowedAt) || app.allowedAt <= 0
    || (app.lastUsedAt !== null && (!Number.isSafeInteger(app.lastUsedAt) || app.lastUsedAt <= 0))
  ) throw new Error("Invalid MCP connection-list app.");
  seenIds.add(app.id);
}

function validatePage(response: MCPConnectionListResponse) {
  if (
    !response || typeof response !== "object"
    || !Number.isSafeInteger(response.authorityRevision) || response.authorityRevision < 0
    || !Array.isArray(response.connections)
    || response.connections.length > mcpConnectionListBounds.maximumPageSize
    || !Number.isSafeInteger(response.activeConnections) || response.activeConnections < 0
    || !Number.isSafeInteger(response.connectionLimit) || response.connectionLimit < 0
    || (response.apps !== undefined && !Array.isArray(response.apps))
    || (response.nextCursor !== null && (
      typeof response.nextCursor !== "string" || !response.nextCursor
      || response.nextCursor.length > mcpConnectionListBounds.cursorBytes
    ))
  ) throw new Error("Invalid MCP connection-list page.");
}

export async function listAllMCPConnections(
  context: MCPConnectionListContext,
): Promise<MCPConnectionListSnapshot> {
  assertCurrent(context);
  const connections: MCPConnectionListItem[] = [];
  // The apps come on the first page alone.
  let apps: MCPConnectionListApp[] | null = null;
  const seenCursors = new Set<string>();
  const seenIds = new Set<string>();
  let cursor: string | undefined;
  let authorityRevision: number | null = null;
  for (;;) {
    const cursorIdentity = cursor ?? "";
    if (seenCursors.has(cursorIdentity)) throw new Error("MCP connection-list cursor repeated.");
    seenCursors.add(cursorIdentity);
    const response = await api.listMCPConnections(
      context.session,
      cursor,
      mcpConnectionListBounds.maximumPageSize,
      context.signal,
    );
    assertCurrent(context);
    validatePage(response);
    if (authorityRevision === null) authorityRevision = response.authorityRevision;
    else if (response.authorityRevision !== authorityRevision) {
      throw new Error("MCP connection-list authority changed during continuation.");
    }
    for (const connection of response.connections) {
      validateConnection(connection, seenIds);
      connections.push(connection);
    }
    if (apps === null) {
      apps = response.apps ?? [];
      for (const app of apps) validateApp(app, seenIds);
    }
    if (!response.nextCursor) {
      assertCurrent(context);
      return {
        authorityRevision, connections,
        activeConnections: response.activeConnections, connectionLimit: response.connectionLimit,
        keyDays: response.keyDays ?? [], apps: apps ?? [],
      };
    }
    cursor = response.nextCursor;
  }
}
