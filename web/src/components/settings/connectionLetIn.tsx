import { Fragment, type ReactNode } from "react";
import type { TFunction } from "i18next";
import type { MCPConnectedBy, MCPConnectionLetIn } from "@/mcpConnectionListWire.generated";

const words = (key: string) => `workspaceSettingsDialog:letIn.${key}`;

/** "B, C, D 외 2개": the agents named, and how many more there are; "" where none is named. */
function listed(shown: readonly string[], count: number, t: TFunction) {
  const more = count - shown.length;
  return shown.length && more > 0 ? t(words("more"), { names: shown.join(", "), count: more }) : shown.join(", ");
}

/**
 * What else ends as the agent `name` is disconnected — the agents it
 * connected, the logins it allowed, the tokens and app passwords it made —
 * and what was made on the screen of a login it allowed, which stays
 * (internal/app/mcp_connection_let_in.go). A workspace's owner is told how
 * many there are of an agent that doesn't reach the workspace, not its name.
 * The question an agent puts to its person says the same (mcp_connection_let_in_said.go).
 */
export function connectionLetInLines(name: string, letIn: MCPConnectionLetIn | undefined, t: TFunction): string[] {
  if (!letIn) return [];
  const { agentCount = 0, logins = 0, tokens = 0, stayingAgentCount = 0, stayingOthers = 0 } = letIn;
  const lines: string[] = [];
  const names = listed(letIn.agents ?? [], agentCount, t);
  const agents = { name, names, agents: t(words("agents"), { count: agentCount }) };
  if (agentCount && logins) lines.push(t(words(names ? "agentsAndLogins" : "unnamedAndLogins"), { ...agents, count: logins }));
  else if (agentCount) lines.push(names ? t(words("agentsAlone"), agents) : t(words("unnamedAlone"), { name, count: agentCount }));
  else if (logins) lines.push(t(words("loginsAlone"), { name, count: logins }));
  if (tokens) lines.push(t(words("tokens"), { name, count: tokens }));
  if (stayingAgentCount) {
    const staying = listed(letIn.stayingAgents ?? [], stayingAgentCount, t);
    lines.push(t(words(staying ? "staying" : "unnamedStaying"), { name, count: stayingAgentCount, names: staying }));
  }
  if (stayingOthers) lines.push(t(words("stayingOthers"), { name, count: stayingOthers }));
  return lines;
}

/** The question's own line, then what else ends or stays, each on a line of its own. */
export function withConnectionLetIn(detail: string, name: string, letIn: MCPConnectionLetIn | undefined, t: TFunction): ReactNode {
  const lines = connectionLetInLines(name, letIn, t);
  return lines.length ? <>{detail}{lines.map((line) => <Fragment key={line}><br />{line}</Fragment>)}</> : detail;
}

/** "‘A’이(가) 연결함", and that A is disconnected where it is. */
export function connectedByWords(by: MCPConnectedBy, t: TFunction) {
  return t(words(by.disconnected ? "byDisconnected" : "by"), { name: by.name });
}
