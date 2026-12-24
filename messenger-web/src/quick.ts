// The reactions one press on a message gives: the workspace's three, read as
// the messenger opens and as an administrator changes them.
import { useMemo, useSyncExternalStore } from "react";

import { frequentlyUsed } from "./emoji";
import { prefNow, useMyPref } from "./myPrefs";
import { keepNames } from "./peopleNames";
import type { TeamPrefs } from "./teamWire.generated";

let quick: string[] = ["white_check_mark", "eyes", "raised_hands"];
const watching = new Set<() => void>();

export function setQuick(names: unknown) {
  if (!Array.isArray(names) || names.length !== 3) return;
  quick = names.map(String);
  watching.forEach((look) => look());
}

/** What the workspace set, as it is read with it (workspace.ts): until then
 * the usual quick reactions stand. */
export function keepTeamPrefs(prefs: TeamPrefs) {
  setQuick(prefs.quick_reactions);
  setPublicFiles(!prefs.disallow_public_file_urls);
  setNameRules(prefs);
}

/** How the workspace shows its people (admin › settings): an author's and a
 * mention's name, the full one or the display one; who sees their email
 * address; whether pronouns show; the words for a display name. */
export type NameRules = {
  realNames: boolean;
  realNamesInMentions: boolean;
  emails: string;
  pronouns: boolean;
  guidelines: string;
  // And what the screens offer (admin › permissions): the analytics to all
  // but guests, a workflow's export, its forms' answers to download.
  statsAdminsOnly: boolean;
  workflowExport: boolean;
  answers: boolean;
  // Canvases' earlier versions, their printing, sharing by owners alone;
  // lists made, and shared by owners alone (admin › settings).
  canvasVersions: boolean;
  canvasPrinting: boolean;
  canvasOwnerShares: boolean;
  listsMade: boolean;
  listOwnerShares: boolean;
  // The channel a new member's screens open at first, "" for the general one.
  startChannel: string;
  // Whether everyone is asked for a picture's words ("always"), or as each
  // chose ("user").
  altReminder: string;
  // The theme an administrator chose for those who chose none, "" none;
  // null until read.
  theme: string | null;
  // Whether its guests of many channels make private channels (guest.ts).
  guestPrivate: boolean;
  // The profile's parts turned off (admin › 프로필), comma separated:
  // sections and the fields everyone fills in.
  profileHidden: string;
  // The channels the sign-up made, as JSON: "first" and "social".
  starters: string;
  // Which lists it began with: "own", or "" made before those.
  firstLists: string;
  // Whether a group with people of other organizations may be made a private channel.
  externalGroupsPrivate: boolean;
  // Whether a workflow's builder may let connected organizations run it.
  workflowsOutside: boolean;
};
let nameRules: NameRules = {
  realNames: false, realNamesInMentions: false, emails: "everyone", pronouns: false, guidelines: "", statsAdminsOnly: false, workflowExport: true, answers: true,
  canvasVersions: true, canvasPrinting: true, canvasOwnerShares: false, listsMade: true, listOwnerShares: false, startChannel: "", altReminder: "user",
  theme: null, guestPrivate: true, profileHidden: "", starters: "", firstLists: "", externalGroupsPrivate: true, workflowsOutside: true,
};
const watchingNames = new Set<() => void>();
const NAME_PREFS: Record<string, keyof NameRules> = {
  display_real_names: "realNames",
  display_real_names_in_mentions: "realNamesInMentions",
  display_email_addresses: "emails",
  allow_display_pronouns: "pronouns",
  custom_username_policy: "guidelines",
  stats_only_admins: "statsAdminsOnly",
  workflow_export_enabled: "workflowExport",
  workflows_export_csv_enabled: "answers",
  canvas_history_enabled: "canvasVersions",
  canvas_printing_enabled: "canvasPrinting",
  canvas_restricted_sharing: "canvasOwnerShares",
  lists_enabled: "listsMade",
  list_restricted_sharing: "listOwnerShares",
  start_channel: "startChannel",
  alt_text_reminder: "altReminder",
  theme: "theme",
  guests_create_private_channels: "guestPrivate",
  profile_hidden: "profileHidden",
  starter_channels: "starters",
  first_lists: "firstLists",
  external_group_to_private: "externalGroupsPrivate",
  workflows_outside: "workflowsOutside",
};

/** Takes what team.prefs.get or a team_pref_change says of them; true when
 * that changed a name. */
export function setNameRules(prefs: Record<string, unknown>): boolean {
  const next = { ...nameRules };
  for (const [pref, rule] of Object.entries(NAME_PREFS)) {
    if (pref in prefs) (next as Record<string, unknown>)[rule] = typeof next[rule] === "boolean" ? prefs[pref] === true
      : prefs[pref] !== null && typeof prefs[pref] === "object" && !Array.isArray(prefs[pref]) ? JSON.stringify(prefs[pref]) : String(prefs[pref] ?? "");
  }
  const renamed = next.realNames !== nameRules.realNames || next.realNamesInMentions !== nameRules.realNamesInMentions;
  nameRules = next;
  watchingNames.forEach((look) => look());
  return renamed;
}

export const nameRulesNow = () => nameRules;
export const useNameRules = () =>
  useSyncExternalStore((look: () => void) => (watchingNames.add(look), () => void watchingNames.delete(look)), () => nameRules);

type Named = { id: string; name?: string; real_name?: string; is_bot?: boolean };

/** A person's name as the workspace shows an author's, or a mention's; an
 * app's bot by its display name (its real name)— its name is the username its answers give. */
export function shownName(user: Named, mention = false): string {
  if (user.is_bot) return user.real_name || user.name || user.id;
  // The reader's own choice (환경설정 › 메시지 및 미디어 › 이름) over the workspace's.
  const own = prefNow(mention ? "names_mention" : "names_author");
  const real = own === "real" ? true : own === "display" ? false : mention ? nameRules.realNamesInMentions : nameRules.realNames;
  return (real ? user.real_name || user.name : user.name || user.real_name) || user.id;
}

// Mentions' names, kept as people are read, for when they show otherwise
// than authors' do.
let mentionNames: Record<string, string> = {};
export function keepMentionNames(people: Named[]) {
  keepNames(people);
  mentionNames = { ...mentionNames, ...Object.fromEntries(people.map((user) => [user.id, shownName(user, true)])) };
}

/** The names a mention shows: the authors' (names), or the mentions' own
 * where the workspace shows them otherwise. */
export function useMentionNames(names: Record<string, string>): Record<string, string> {
  const rules = useNameRules();
  const author = useMyPref("names_author"), mention = useMyPref("names_mention");
  return useMemo(() => (rules.realNames === rules.realNamesInMentions && author === mention ? names : { ...names, ...mentionNames }), [names, rules, author, mention]);
}

// Whether a file's link for anyone may be made here (Slack's
// disallow_public_file_urls, read with the reactions).
let publicFiles = true;
const watchingPublic = new Set<() => void>();

export function setPublicFiles(allowed: boolean) {
  publicFiles = allowed;
  watchingPublic.forEach((look) => look());
}

export const usePublicFiles = () =>
  useSyncExternalStore((look: () => void) => (watchingPublic.add(look), () => void watchingPublic.delete(look)), () => publicFiles);

const watch = (look: () => void) => {
  watching.add(look);
  return () => void watching.delete(look);
};

/** The workspace's three, as it set them. */
export const useWorkspaceQuick = () => useSyncExternalStore(watch, () => quick);

/** The three a press on a message gives the reader: their most used, the
 * three they chose, else the workspace's (환경설정 › 메시지 및 미디어). */
export function useQuick(): string[] {
  const workspace = useWorkspaceQuick();
  const mode = useMyPref("quick_reactions_mode");
  const mine = useMyPref("quick_reactions_mine");
  return useMemo(() => {
    if (mode === "frequent") return frequentlyUsed().slice(0, 3).map((one) => one.name);
    const chosen = (mine ?? "").split(",").filter(Boolean);
    return chosen.length === 3 ? chosen : workspace;
  }, [mode, mine, workspace]);
}
