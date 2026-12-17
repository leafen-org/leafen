import type { Dispatch, SetStateAction } from "react";
import { LeafenApiError } from "@/apiTransport";
import { teamspaceErrorCodes, type TeamspaceMember, type TeamspaceMutationInput, type TeamspaceSnapshotResponse } from "@/teamspaceWire.generated";
import type { createNativeTeamspaceBrowser } from "@/lib/nativeTeamspaceBrowser";
import type { DialogTeamspace } from "./teamspaceDialogModel";

type MemberChange = Omit<TeamspaceMutationInput, "requestId">;

/** The writes that change who is in a teamspace, or with which role. */
export function teamspaceMemberAction(action: string): boolean {
  return action === "add_member" || action === "update_member" || action === "remove_member";
}

/**
 * A member added, changed or taken out from the teamspace window, as its
 * answer came: one taken out leaves the list, and one's own new role shows on
 * the teamspace at once. Who manages the teamspace — its owners who answer
 * for it, or the workspace's owner standing in where none does — then is read
 * again with the teamspaces (the window's snapshot), so the members' role
 * menus follow at once rather than at the workspace's next change check: a workspace owner
 * who just stopped owning it is no longer offered roles the server refuses
 * them. A refused change (`applied` false) reads again, the teamspace
 * having changed meanwhile, and one pressed on a member's row — a role, taking
 * them out, a request answered — says why in a notice (`refused`, answering
 * true): the window's line under its tab is out of sight below a long list
 * (2026-12-11: a role refused to a member who doesn't manage it showed
 * nothing in view).
 */
export function followTeamspaceMemberChange(input: MemberChange, applied: boolean, {
  currentUserId, setMembers, setTeamspaces, browser, publishSnapshot, notify,
}: {
  currentUserId: string;
  setMembers: Dispatch<SetStateAction<TeamspaceMember[]>>;
  setTeamspaces: Dispatch<SetStateAction<DialogTeamspace[]>>;
  browser: Pick<ReturnType<typeof createNativeTeamspaceBrowser>, "readSnapshot">;
  publishSnapshot(result: TeamspaceSnapshotResponse): void;
  notify(message: string, tone: "error"): void;
}, refused?: string): boolean {
  const told = Boolean(refused) && !applied && (input.action === "update_member" || input.action === "remove_member" || input.action === "respond");
  if (told) notify(refused as string, "error");
  if (!input.teamspaceId || !teamspaceMemberAction(input.action)) return told;
  if (applied && input.action === "remove_member") {
    setMembers((current) => current.filter((member) => (
      member.principalType !== input.principalType || member.principalId !== input.principalId
    )));
  } else if (applied && input.principalType === "user" && input.principalId === currentUserId && input.memberRole) {
    const role = input.memberRole;
    setTeamspaces((current) => current.map((item) => item.id === input.teamspaceId ? {
      ...item, joined: true, membershipRole: role, role,
    } : item));
  }
  void browser.readSnapshot().then((result) => { if (result) publishSnapshot(result); }).catch(() => undefined);
  return told;
}

/**
 * The words (a key of teamspaceDialog) a refused teamspace change says, by
 * the server's reason, or "" for a failure that isn't the teamspace's
 * refusal: its rules — a private one is never a default, everyone stays in
 * a default one (leaving it said as its leave button says it), a teamspace
 * keeps an owner, a workspace keeps a default —, a teamspace changed
 * meanwhile, and a change refused to one who sees it (teamspaceDeniedKey).
 * Every place that sends a teamspace change says its refusals so.
 */
export function teamspaceRefusalKey(input: MemberChange, cause: unknown): string {
  const code = cause instanceof LeafenApiError ? cause.code : "";
  switch (code) {
    case teamspaceErrorCodes.privateDefault:
      return "error.privateDefault";
    case teamspaceErrorCodes.defaultMember:
      return input.action === "leave" ? "manageSection.leaveDefault" : "error.defaultMember";
    case teamspaceErrorCodes.lastOwner:
      return input.action === "leave" ? "leave.lastOwner" : "error.lastOwner";
    case teamspaceErrorCodes.defaultRequired:
      return "error.defaultRequired";
    case teamspaceErrorCodes.conflict:
      return "error.conflict";
    case teamspaceErrorCodes.denied:
      return `error.${teamspaceDeniedKey(input, (cause as LeafenApiError).fields)}`;
    default:
      return "";
  }
}

/**
 * Which words say why the server refused a change to one who sees the
 * teamspace (LEAFEN_TEAMSPACE_DENIED), by the change: its members, its
 * archiving or restoring, its being a default, its access level (the field
 * the refusal names) or its other settings and deleting it, joining one that
 * isn't joined at once, asking to join one that takes no requests, and
 * leaving one a group keeps the reader in.
 */
export function teamspaceDeniedKey(input: MemberChange, fields: string[] | undefined) {
  switch (input.action) {
    case "join":
      return "joinDenied";
    case "request":
      return "requestDenied";
    case "leave":
      return "leaveDenied";
    case "archive":
    case "restore":
      return "archiveDenied";
    case "set_default":
      return "defaultDenied";
    case "update":
      return fields?.includes("access") ? "accessDenied" : "settingsDenied";
    case "delete":
      return "settingsDenied";
    default:
      return "membersDenied";
  }
}
