import { request } from "./apiTransport";
import type { Session } from "./types";

// A Notion-compatible integration's connection, which the person answers in
// the app (components/mcp/NotionAuthorizationPage.tsx).

// returnHost: the host it goes back to, as its consent card shows it;
// returnsHere: that is a program on the computer that started the connection;
// keysOffWorkspaces: the person's workspaces whose organizations turned keys
// off, where it can't connect.
export type NotionOAuthRequest = {
  clientName: string; redirectUri: string; returnHost: string; returnsHere: boolean; scopes: string[];
  keysOffWorkspaces?: string[];
};

export type NotionOAuthApproval = {
  requestId: string;
  clientId: string;
  redirectUri: string;
  workspaceId: string;
  state: string;
  resourceIds: string[];
};

export function readNotionOAuthRequest(session: Session, clientId: string, redirectUri: string, signal?: AbortSignal) {
  return request<NotionOAuthRequest>("/notion/oauth/requests", {
    method: "POST", body: JSON.stringify({ clientId, redirectUri }), signal,
  }, session);
}

export function approveNotionOAuthRequest(session: Session, approval: NotionOAuthApproval, signal?: AbortSignal) {
  return request<{ redirectUrl: string }>("/notion/oauth/authorizations", {
    method: "POST", body: JSON.stringify(approval), signal,
  }, session);
}
