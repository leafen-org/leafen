import type { WorkspaceDeletionPhase, WorkspaceDeletionResponse } from "@/workspaceMembershipWire.generated";
import { linkOrigin } from "@/lib/serverOrigin";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";

export function normalizeWorkspaceSlug(value: string) {
  return value
    .trim()
    .toLowerCase()
    .replace(/\s+/gu, "-")
    .replace(/[^a-z0-9-]/gu, "")
    .replace(/-+/gu, "-")
    .replace(/^-|-$/gu, "");
}

/**
 * The workspace's address as others open it: at the server's public address
 * when it has one, as a copied link is (linkOrigin), not the address this
 * window happens to be on — this computer's own (127.0.0.1) opens nowhere
 * else.
 */
export function workspaceUrlPrefix() {
  if (typeof window === "undefined") return pagesAddress("/workspace/");
  return `${linkOrigin().replace(/^https?:\/\//u, "")}${pagesAddress("/workspace/")}`;
}

export function workspaceDeletionPhaseKey(
  phase: WorkspaceDeletionPhase | "starting" | undefined,
) {
  switch (phase) {
    case "pages":
    case "files":
      return "deletionContent";
    case "residue":
      return "deletionRecords";
    case "final":
    case "completed":
      return "deletionFinish";
    default:
      return "deletionChecking";
  }
}

export function workspaceDeletionDeletedRecords(
  result: WorkspaceDeletionResponse | undefined,
) {
  if (!result) return 0;
  return Math.max(0, result.progress.pages) + Math.max(0, result.progress.files);
}

export function workspaceSettingsRevision(revision: number | undefined) {
  return Number.isSafeInteger(revision) && (revision ?? -1) >= 0 ? revision ?? 0 : 0;
}
