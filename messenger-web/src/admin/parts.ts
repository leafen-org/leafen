// The admin pages' parts and the words each goes by, in the groups the
// pages' left side lists them — read too by the tab's title while a part is
// open, without loading the pages.
import type { Word } from "../words";

export type AdminPart = "workspaces" | "members" | "groups" | "invites" | "profiles" | "channels" | "apps" | "customize" | "holds" | "dlp" | "barriers" | "rules" | "about" | "thisWorkspace" | "slack" | "import" | "export" | "logs"
  | "analytics" | "analyticsMembers" | "analyticsChannels" | "security" | "accessLogs" | "advisor" | "deleteWorkspace" | "transferOwnership" | "connections" | "accountTypes"
  | "orgOverview" | "orgWorkspaces" | "orgMembers" | "orgChannels" | "orgHuddles" | "orgWorkflows" | "orgAgents";

export const GROUPS: [Word, [AdminPart, Word][]][] = [
  // The organization's workspaces, first: an organization of several looks after them all from here.
  ["adminWorkspaces", [["workspaces", "allWorkspacesPlain"]]],
  ["adminPeople", [["members", "adminMembers"], ["groups", "adminGroups"], ["invites", "adminInvites"], ["profiles", "adminProfiles"]]],
  ["adminSettings", [["rules", "adminRules"], ["about", "adminAbout"], ["customize", "adminCustomize"], ["channels", "adminChannels"], ["apps", "adminAppsTitle"], ["thisWorkspace", "twTitle"]]],
  // What is shared with other organizations.
  ["adminConnect", [["connections", "connNav"]]],
  ["adminAnalytics", [["analytics", "anOverview"], ["analyticsMembers", "anMembers"], ["analyticsChannels", "anChannels"]]],
  // The whole organization's, for its own administrators, where it has several workspaces.
  // What its people do first, then what they do it in and with.
  ["anOrgGroup", [["orgOverview", "anOverview"], ["orgMembers", "anMembers"], ["orgChannels", "anChannels"], ["orgHuddles", "anHuddles"], ["orgWorkspaces", "anWorkspaces"], ["orgAgents", "anAgents"], ["orgWorkflows", "anWorkflows"]]],
  ["atRoles", [["accountTypes", "atTitle"]]],
  ["adminSecurity", [["advisor", "advTitle"], ["security", "secTitle"], ["accessLogs", "accessTitle"]]],
  ["adminData", [["slack", "adminSlack"], ["import", "adminImport"], ["export", "adminExport"], ["holds", "adminHolds"], ["dlp", "adminDlp"], ["barriers", "adminBarriers"], ["logs", "adminLogs"]]],
];

/** The whole organization's analytics. */
export const ORG_ANALYTICS: AdminPart[] = ["orgOverview", "orgMembers", "orgChannels", "orgHuddles", "orgWorkspaces", "orgAgents", "orgWorkflows"];

/** The parts that are the organization's, not a workspace's: its workspaces,
 * the company's groups and its own analytics. */
export const ORG_PARTS: AdminPart[] = ["workspaces", "groups", ...ORG_ANALYTICS];

// The organization's analytics by the words that tell them from a workspace's.
const ORG_WORDS: Partial<Record<AdminPart, Word>> = {
  orgOverview: "anOrgOverview", orgWorkspaces: "anOrgWorkspacesTitle", orgMembers: "anOrgMembersTitle", orgChannels: "anOrgChannelsTitle", orgHuddles: "anHuddlesTitle", orgWorkflows: "anOrgWorkflowsTitle", orgAgents: "anAgentsTitle",
};

// The pages listed nowhere: reached from the settings, or a member's row.
const UNLISTED: Partial<Record<AdminPart, Word>> = { deleteWorkspace: "wsDelete", transferOwnership: "ownTransfer" };

/** The word a part goes by; the pages' own for one listed nowhere. */
export function partWord(part: AdminPart): Word {
  if (ORG_WORDS[part]) return ORG_WORDS[part];
  return UNLISTED[part] ?? GROUPS.flatMap(([, parts]) => parts).find(([one]) => one === part)?.[1] ?? "adminTitle";
}
