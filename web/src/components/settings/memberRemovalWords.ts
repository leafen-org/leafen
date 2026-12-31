import type { TFunction } from "i18next";
import { api } from "@/api";
import { readOrganizationMemberLeftBehind } from "@/organizationSettingsApi";
import type { Session } from "@/types";

/** The window opens without the numbers where they take longer than this. */
const WAITED_MS = 3000;

/**
 * What the window that asks before someone is taken out of a workspace says
 * under its question: what closes to them, how many pages go on opening for
 * them as a guest, and how many only they opened, which an owner can take on
 * once they are out, each number starting its own line. Numbers not read, or
 * not in time, are left out.
 */
export async function memberRemovalWords(session: Session, workspaceId: string, userId: string, t: TFunction<"workspaceSettingsDialog">) {
  const left = await api.readWorkspaceMemberLeftBehind(session, workspaceId, userId, AbortSignal.timeout(WAITED_MS)).catch(() => null);
  return [t("memberRemoveConfirmDetail"),
    left && left.guestPages > 0 && t("memberRemoveGuestPages", { count: left.guestPages }),
    left && left.privatePages > 0 && t("memberRemovePrivatePages", { count: left.privatePages })].filter(Boolean).join("\n");
}

/** The same of someone taken out of an organization, where the pages shared with them close too: those only they opened, in all its workspaces. */
export async function organizationMemberRemovalWords(session: Session, organizationId: string, membershipId: string, t: TFunction<"workspaceSettingsDialog">) {
  const left = await readOrganizationMemberLeftBehind(session, organizationId, membershipId, AbortSignal.timeout(WAITED_MS)).catch(() => null);
  return [t("removeOrgMemberConfirmDetail"),
    left && left.privatePages > 0 && t("removeOrgMemberPrivatePages", { count: left.privatePages })].filter(Boolean).join("\n");
}
