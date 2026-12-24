// What the analytics tables of a workspace and of an organization are of: the
// members, the public channels, the organization's workspaces and its
// workflows, each with its columns (AnalyticsTable.tsx draws them).
import * as I from "../icons";
import { fieldName } from "../profileLayout";
import type { Word, Words } from "../words";
import type { AdminShared } from "./AdminPage";
import { AnalyticsTable, type Column, type Narrow, type Row, type TableSpec } from "./AnalyticsTable";

const ROLES: Record<string, Word> = {
  primary_owner: "rolePrimaryOwner", owner: "roleOwner", admin: "roleAdmin", member: "roleMember",
  multi_channel_guest: "roleGuest", single_channel_guest: "roleSingleGuest",
  org_primary_owner: "anOrgPrimaryOwner", org_owner: "anOrgOwner", org_admin: "anOrgAdmin",
};

const MEMBER_COLUMNS: Column[] = [
  { id: "user_id", word: "anColUserId", kind: "text", group: "basics" },
  { id: "name", word: "anColUsername", kind: "text", group: "basics" },
  { id: "display_name", word: "anColDisplay", kind: "text", group: "basics" },
  { id: "email", word: "anColEmail", kind: "text", group: "basics" },
  { id: "account_type", word: "anColType", kind: "word", words: ROLES, group: "basics" },
  { id: "created", word: "anColCreated", kind: "date", group: "basics" },
  { id: "claimed", word: "anColClaimed", kind: "date", group: "basics" },
  { id: "deactivated", word: "anColDeactivated", kind: "date", group: "basics" },
  { id: "active_days", word: "anColActiveDays", kind: "number", group: "activity" },
  { id: "active_days_desktop", word: "anColActiveDesktop", kind: "number", group: "activity" },
  { id: "active_days_android", word: "anColActiveAndroid", kind: "number", group: "activity" },
  { id: "active_days_ios", word: "anColActiveIOS", kind: "number", group: "activity" },
  { id: "messages_posted", word: "anColPosted", kind: "number", group: "activity" },
  { id: "channel_messages_posted", word: "anColChannelPosted", kind: "number", group: "activity" },
  { id: "reactions_added", word: "anColReactions", kind: "number", group: "activity" },
  { id: "last_active", word: "anColLast", kind: "day", group: "activity" },
  { id: "last_active_desktop", word: "anColLastDesktop", kind: "day", group: "activity" },
  { id: "last_active_android", word: "anColLastAndroid", kind: "day", group: "activity" },
  { id: "last_active_ios", word: "anColLastIOS", kind: "day", group: "activity" },
];

const CHANNEL_COLUMNS: Column[] = [
  { id: "created", word: "anColChCreated", kind: "date", group: "basics" },
  { id: "external_orgs", word: "anColExternal", kind: "number", group: "basics" },
  { id: "last_active", word: "anColLast", kind: "day", group: "basics" },
  { id: "total_members", word: "anColTotal", kind: "number", group: "basics" },
  { id: "full_members", word: "anColFull", kind: "number", group: "basics" },
  { id: "guests", word: "anColGuests", kind: "number", group: "basics" },
  { id: "messages_posted", word: "anColPosted", kind: "number", group: "activity" },
  { id: "messages_posted_by_members", word: "anColByMembers", kind: "number", group: "activity" },
  { id: "members_who_posted", word: "anColPosters", kind: "number", group: "activity" },
  { id: "members_who_posted_change", word: "anColPostersChange", kind: "change", group: "activity" },
  { id: "members_who_viewed", word: "anColViewers", kind: "number", group: "activity" },
  { id: "reactions_added", word: "anColReactions", kind: "number", group: "activity" },
  { id: "members_who_reacted", word: "anColReactors", kind: "number", group: "activity" },
];

const PLACES: Column = { id: "workspaces", word: "anColPlaces", kind: "places", group: "basics" };
const memberName = (row: Row) => String(row.display_name || row.real_name || row.name);
const channelName = (row: Row) => `# ${String(row.name)}`;
const publicOnly = (t: Words) => <span className="m-dim" title={t("anPublicOnlyHelp")}>{t("anPublicOnly")} <I.Info size={12} /></span>;

const MEMBERS: TableSpec = {
  kind: "members", method: "analytics.members", field: "members", id: "user_id", title: "anMembersTitle", count: "anMemberCount", find: "anFilterMembers",
  columns: MEMBER_COLUMNS, first: ["account_type", "created", "active_days", "messages_posted"], days: 30, month: true, nameOf: memberName,
};
const CHANNELS: TableSpec = {
  kind: "channels", method: "analytics.channels", field: "channels", id: "channel_id", title: "anChannelsTitle", count: "anChannelCount", find: "anFilterChannels",
  columns: CHANNEL_COLUMNS, first: ["created", "total_members", "messages_posted", "members_who_posted", "members_who_viewed"], days: 30, month: true, nameOf: channelName, aside: publicOnly,
};

const after = (columns: Column[], id: string, more: Column[]): Column[] => columns.flatMap((one) => (one.id === id ? [one, ...more] : [one]));
/** The filter by workspace, where there are several. */
const byPlace = (places: { id: string; name: string }[]): Narrow[] =>
  places.length > 1 ? [{ id: "place", title: "anFilterPlaces", choices: places.map((one) => [one.id, one.name]), keeps: (row, chosen) => ((row.workspaces as string[]) ?? []).some((one) => chosen.has(one)) }] : [];

const ORG_WORKSPACES: TableSpec = {
  kind: "org-workspaces", method: "analytics.organization.workspaces", field: "workspaces", id: "team_id", title: "anOrgWorkspacesTitle", count: "anWorkspaceCount", find: "anFilterWorkspaces",
  columns: [
    { id: "domain", word: "anColDomain", kind: "text", group: "basics" },
    { id: "created", word: "anColChCreated", kind: "date", group: "basics" },
    { id: "total_members", word: "anColTotal", kind: "number", group: "basics" },
    { id: "full_members", word: "anColFull", kind: "number", group: "basics" },
    { id: "guests", word: "anColGuests", kind: "number", group: "basics" },
    { id: "apps", word: "anColApps", kind: "number", group: "basics" },
    { id: "public_channels", word: "anColOwnChannels", kind: "number", group: "basics" },
    { id: "shared_public_channels", word: "anColSharedChannels", kind: "number", group: "basics" },
    { id: "active_members", word: "anColActive", kind: "number", group: "activity" },
    { id: "active_members_share", word: "anColActiveShare", kind: "percent", group: "activity" },
    { id: "active_members_change", word: "anColActiveChange", kind: "change", group: "activity" },
    { id: "members_who_posted", word: "anColPosters", kind: "number", group: "activity" },
    { id: "files_added", word: "anFiles", kind: "number", group: "activity" },
    { id: "messages_posted_by_members", word: "anColByMembers", kind: "number", group: "activity" },
    { id: "messages_public", word: "anColInOwn", kind: "number", group: "activity" },
    { id: "messages_shared", word: "anColInShared", kind: "number", group: "activity" },
    { id: "messages_private", word: "anColInPrivate", kind: "number", group: "activity" },
    { id: "messages_dm", word: "anColInDms", kind: "number", group: "activity" },
    { id: "messages_public_share", word: "anColPublicMessages", kind: "percent", group: "activity" },
    { id: "views_public_share", word: "anColPublicViews", kind: "percent", group: "activity" },
  ],
  first: ["created", "total_members", "guests", "active_members", "active_members_change", "members_who_posted", "apps", "public_channels", "messages_posted_by_members", "views_public_share"],
  days: 30, month: true, nameOf: (row) => String(row.name),
};

const ORG_MEMBERS: TableSpec = {
  ...MEMBERS, kind: "org-members", method: "analytics.organization.members", title: "anOrgMembersTitle",
  columns: after(after(after(MEMBER_COLUMNS, "deactivated", [PLACES]), "active_days_ios", [{ id: "outside_days", word: "anColOutsideDays", kind: "number", group: "activity" }]), "reactions_added", [
    { id: "files_added", word: "anFiles", kind: "number", group: "activity" },
    { id: "huddles", word: "anColHuddles", kind: "number", group: "activity" },
    { id: "workflow_runs", word: "anColRunsStarted", kind: "number", group: "activity" },
  ]),
  // What their profiles say in the organization's own fields, each a column.
  more: (t, answer) => ((answer.profile_fields as { id: string; label: string; standard?: string }[] | null) ?? [])
    .map((one) => ({ id: one.id, word: "anProfileFields", label: fieldName(t, one), kind: "text", group: "profile" })),
  first: ["account_type", "created", "workspaces", "active_days", "messages_posted"],
  // Those of a workspace whose members' analytics are off aren't among them.
  note: (t, answer) => (Number(answer.workspaces_left_out) > 0 ? <p className="m-dim">{t("anPlacesLeftOut", { count: Number(answer.workspaces_left_out) })}</p> : null),
  filters: (t, places) => [
    { id: "type", title: "anColType", choices: (["member", "single_channel_guest", "multi_channel_guest", "org_owner", "org_admin"] as const).map((one) => [one, t(ROLES[one]!)]),
      keeps: (row, chosen) => chosen.has(row.account_type === "org_primary_owner" ? "org_owner" : String(row.account_type)) },
    ...byPlace(places),
  ],
};

const ORG_CHANNELS: TableSpec = {
  ...CHANNELS, kind: "org-channels", method: "analytics.organization.channels", title: "anOrgChannelsTitle",
  columns: [...after(CHANNEL_COLUMNS, "created", [PLACES]), { id: "huddles", word: "anColHuddlesHere", kind: "number", group: "activity" }],
  first: ["created", "workspaces", "total_members", "messages_posted", "members_who_posted", "members_who_viewed"],
  filters: (_t, places) => byPlace(places),
};

const TRIGGERS: Record<string, Word> = {
  link: "wfStartLink", schedule: "wfStartSchedule", reaction: "wfStartReaction", keyword: "wfStartKeyword", joined: "wfStartJoined", list_item: "wfStartList", webhook: "wfStartWebhook",
};
const ORG_WORKFLOWS: TableSpec = {
  kind: "org-workflows", method: "analytics.organization.workflows", field: "workflows", id: "workflow_id", title: "anOrgWorkflowsTitle", count: "anWorkflowCount", find: "anFilterWorkflows",
  columns: [
    { id: "workflow_id", word: "anColWorkflowId", kind: "text", group: "basics" },
    { id: "description", word: "anColAbout", kind: "text", group: "basics" },
    PLACES,
    { id: "managers", word: "anColManagers", kind: "places", group: "basics" },
    { id: "created", word: "anColChCreated", kind: "date", group: "basics" },
    { id: "updated", word: "anColUpdated", kind: "date", group: "basics" },
    { id: "published", word: "anColPublished", kind: "date", group: "basics" },
    { id: "last_run", word: "anColLastRun", kind: "date", group: "basics" },
    { id: "status", word: "anColStatus", kind: "word", words: { published: "anPublished", unpublished: "anUnpublished", deleted: "anDeleted" }, group: "basics" },
    { id: "steps", word: "anColSteps", kind: "number", group: "basics" },
    { id: "trigger", word: "anColTrigger", kind: "word", words: TRIGGERS, group: "basics" },
    { id: "runs", word: "anColRuns", kind: "number", group: "activity" },
    { id: "people", word: "anColRunPeople", kind: "number", group: "activity" },
  ],
  first: ["published", "trigger", "status", "runs", "people"],
  // Those published, until others are asked for.
  starts: { status: ["published"] },
  days: 28, nameWord: "anColWorkflow", nameOf: (row) => String(row.name), empty: "anNoWorkflows",
  note: (t, answer) => <p className="m-dim">{t("anRunsKept", { count: Number(answer.runs_kept_days) })}</p>,
  filters: (t, places) => [
    { id: "status", title: "anColStatus", choices: [["published", t("anPublished")], ["unpublished", t("anUnpublished")], ["deleted", t("anDeleted")]], keeps: (row, chosen) => chosen.has(String(row.status)) },
    ...byPlace(places),
  ],
};

export const AnalyticsMembers = (props: AdminShared) => <AnalyticsTable {...props} spec={MEMBERS} />;
export const AnalyticsChannels = (props: AdminShared) => <AnalyticsTable {...props} spec={CHANNELS} />;
export const OrgWorkspacesAnalytics = (props: AdminShared) => <AnalyticsTable {...props} spec={ORG_WORKSPACES} />;
export const OrgMembersAnalytics = (props: AdminShared) => <AnalyticsTable {...props} spec={ORG_MEMBERS} />;
export const OrgChannelsAnalytics = (props: AdminShared) => <AnalyticsTable {...props} spec={ORG_CHANNELS} />;
export const OrgWorkflowsAnalytics = (props: AdminShared) => <AnalyticsTable {...props} spec={ORG_WORKFLOWS} />;
