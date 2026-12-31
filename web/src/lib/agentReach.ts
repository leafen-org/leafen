import type { Page } from "@/types";

/**
 * What a new agent's connection, or a key made by hand, reaches: everything
 * its person does, or only the pages they chose in one workspace and the
 * pages under them, from its first moment
 * (internal/app/mcp_connection_given_pages.go).
 */
export type AgentReach = { chosen: false } | { chosen: true; workspaceId: string; pages: readonly Page[] };

export const REACHES_ALL: AgentReach = { chosen: false };

/** The most pages a connection is kept to (internal/app/mcp_token_pages.go). */
export const REACH_MOST_PAGES = 100;

/** The pages a connection is asked to be kept to, undefined for all its person reaches. */
export function reachPageIds(reach: AgentReach): string[] | undefined {
  return reach.chosen ? reach.pages.map((page) => page.id) : undefined;
}

/** Kept to chosen pages with none chosen yet: nothing is made of it, as it would reach everything or nothing. */
export function reachUndecided(reach: AgentReach): boolean {
  return reach.chosen && !reach.pages.length;
}
