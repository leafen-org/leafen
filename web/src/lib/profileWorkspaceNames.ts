import type { ProfileWorkspace } from "./profileRegistry";
import { listed } from "@/lib/sentenceGap";

// How many of a server account's workspaces are named beside it before saying how many more.
const NAMED_WORKSPACES = 3;

/**
 * The workspaces a server account is told apart by where the app names it —
 * settings' server accounts, the desktop start screen's choice of server —
 * as a server's own name (a plant's alias, a host) may not say whose it is:
 * the first few names, and how many more there are.
 */
export function namedWorkspaces(workspaces: readonly ProfileWorkspace[]): { names: string; more: number } {
  const names = listed(workspaces.slice(0, NAMED_WORKSPACES).map((item) => item.name).filter(Boolean));
  return { names, more: names ? Math.max(0, workspaces.length - NAMED_WORKSPACES) : 0 };
}
