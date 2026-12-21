// The admin pages' parts and the words each goes by, in the groups the
// pages' left side lists them — read too by the tab's title while a part is
// open, without loading the pages.
import type { Word } from "../words";

export type AdminPart = "workspaces" | "members" | "groups" | "invites" | "profiles" | "channels" | "apps" | "customize" | "holds" | "dlp" | "barriers" | "rules" | "about" | "slack" | "import" | "export" | "logs"
  | "analytics" | "analyticsMembers" | "analyticsChannels" | "security" | "accessLogs" | "deleteWorkspace" | "connections" | "accountTypes";

export const GROUPS: [Word, [AdminPart, Word][]][] = [
  // The organization's workspaces, as a Grid's organization pages list them first.
  ["adminWorkspaces", [["workspaces", "allWorkspacesPlain"]]],
  ["adminPeople", [["members", "adminMembers"], ["groups", "adminGroups"], ["invites", "adminInvites"], ["profiles", "adminProfiles"]]],
  ["adminSettings", [["rules", "adminRules"], ["about", "adminAbout"], ["customize", "adminCustomize"], ["channels", "adminChannels"], ["apps", "adminAppsTitle"]]],
  // Slack's group of the same place, named without its trademark.
  ["adminConnect", [["connections", "connNav"]]],
  ["adminAnalytics", [["analytics", "anOverview"], ["analyticsMembers", "anMembers"], ["analyticsChannels", "anChannels"]]],
  ["atRoles", [["accountTypes", "atTitle"]]],
  ["adminSecurity", [["security", "secTitle"], ["accessLogs", "accessTitle"]]],
  ["adminData", [["slack", "adminSlack"], ["import", "adminImport"], ["export", "adminExport"], ["holds", "adminHolds"], ["dlp", "adminDlp"], ["barriers", "adminBarriers"], ["logs", "adminLogs"]]],
];

/** The parts that are the organization's, as a Grid's organization pages
 * (not a workspace's admin) have them: its workspaces and the company's
 * groups. */
export const ORG_PARTS: AdminPart[] = ["workspaces", "groups"];

/** The word a part goes by; the pages' own for one listed nowhere. */
export function partWord(part: AdminPart): Word {
  return GROUPS.flatMap(([, parts]) => parts).find(([one]) => one === part)?.[1] ?? "adminTitle";
}
