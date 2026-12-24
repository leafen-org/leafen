import type { NotionImportArrival } from "./useNotionImportController";

/**
 * The token's step of Notion's window, kept for this tab while the window
 * stands at it, with how it was come to. The person goes to Notion to make
 * the token and may be away for a good while: a window closed meanwhile — a
 * press beside it as they come back is enough —, the settings with it, or a
 * tab the browser loaded again, opens from its Notion card at that step once
 * more (useImportSources), where it opened at its start, the token's field
 * nowhere to be seen. The panel keeps it and lets it go as its steps go on
 * (NotionImportPanel).
 */
const stepKey = (userId: string, workspaceId: string) => `leafen:v2:notion-token-step:${userId}:${workspaceId}`;

export function keepNotionTokenStep(userId: string, workspaceId: string, arrival: Exclude<NotionImportArrival, "">): void {
  try {
    window.sessionStorage.setItem(stepKey(userId, workspaceId), arrival);
  } catch {
    // No session storage: the window opens at its start again.
  }
}

export function keptNotionTokenStep(userId: string, workspaceId: string): NotionImportArrival {
  try {
    const kept = window.sessionStorage.getItem(stepKey(userId, workspaceId));
    return kept === "agent" || kept === "token" || kept === "direct" ? kept : "";
  } catch {
    return "";
  }
}

export function letGoNotionTokenStep(userId: string, workspaceId: string): void {
  try {
    window.sessionStorage.removeItem(stepKey(userId, workspaceId));
  } catch {
    // Nothing was kept.
  }
}
