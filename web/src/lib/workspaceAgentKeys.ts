import { request } from "@/apiTransport";
import type { KeyRefusal } from "@/lib/keyRefusal";
import type { MCPConnectedBy, MCPConnectionLetIn } from "@/mcpConnectionListWire.generated";
import type { Session } from "@/types";

/** An agent key that reaches a workspace, for its owner: never its value. */
export type WorkspaceAgentKey = {
  id: string;
  name: string;
  person: { id: string; name: string };
  /** An agent connection — its person's in all their workspaces — rather than an MCP token. */
  agent: boolean;
  /** An OAuth connection renews itself while its agent uses it. */
  oauth: boolean;
  createdAt: number;
  lastUsedAt?: number;
  expiresAt?: number;
  status: "active" | "expired";
  /** Where the workspace's organization's key policy refuses it now (internal/app/key_list_policy.go). */
  keyRefusal?: KeyRefusal;
  /** The agent that let it in, and what ends with it (internal/app/mcp_connection_let_in.go). */
  connectedBy?: MCPConnectedBy;
  letIn?: MCPConnectionLetIn;
};

function connectionsPath(workspaceId: string) {
  return `/workspaces/${encodeURIComponent(workspaceId)}/connections`;
}

/** Every agent key that reaches the workspace (internal/app/workspace_agent_keys.go). */
export function listWorkspaceAgentKeys(session: Session, workspaceId: string, signal?: AbortSignal) {
  return request<{ items: WorkspaceAgentKey[] }>(`${connectionsPath(workspaceId)}?kind=agent-keys`, { signal }, session);
}

/** Ends a key that reaches the workspace, as its owner. */
export function disconnectWorkspaceAgentKey(session: Session, workspaceId: string, keyId: string) {
  return request<void>(`${connectionsPath(workspaceId)}/${encodeURIComponent(keyId)}/disconnect?kind=agent-key`, { method: "POST" }, session);
}
