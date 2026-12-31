import type {
  CommentActorProfile,
  NotificationInboxRecord,
} from "@/commentWire.generated";
import { LEAFEN_ANONYMOUS_USER_ID, LEAFEN_SYSTEM_USER_ID, personAvatarValue, personName } from "@/lib/peopleDirectory";
import type { Page } from "@/types";
import { pageMapOf } from "@/lib/pageIndex";
import { PAGES_PATH } from "@/lib/pagesEntrance";
import { pagesPageAt } from "@/lib/pagesAddressSpace.mjs";

/**
 * What the inbox lists: the personal
 * notifications still in it, only the unread ones, the archived ones, or
 * every workspace update.
 */
export type InboxState = "inbox" | "unread" | "archived" | "workspace";

export const INBOX_STATES: InboxState[] = ["inbox", "unread", "archived", "workspace"];

/** The kinds of notification the inbox filter's "유형" can hide. */
export type InboxType = "permissions" | "discussions" | "mentions" | "automations" | "updates" | "workspace";

export const INBOX_TYPES: InboxType[] = ["permissions", "discussions", "mentions", "automations", "updates", "workspace"];

export type InboxFilter = { state: InboxState; hidden: ReadonlySet<InboxType> };

const inboxFilterKey = (userId: string) => `leafen:inbox-filter:${userId}`;

/**
 * What the inbox lists and which kinds it hides, kept for the person on
 * this device: the inbox opens with the filter last set, after a
 * reload too.
 */
export function readInboxFilter(userId: string): InboxFilter {
  try {
    const raw = window.localStorage.getItem(inboxFilterKey(userId));
    const parsed = raw ? JSON.parse(raw) as { state?: unknown; hidden?: unknown } : null;
    const state = INBOX_STATES.find((value) => value === parsed?.state) ?? "inbox";
    const hidden = Array.isArray(parsed?.hidden) ? INBOX_TYPES.filter((type) => (parsed.hidden as unknown[]).includes(type)) : [];
    return { state, hidden: new Set(hidden) };
  } catch {
    return { state: "inbox", hidden: new Set() };
  }
}

export function storeInboxFilter(userId: string, filter: InboxFilter) {
  try {
    window.localStorage.setItem(inboxFilterKey(userId), JSON.stringify({ state: filter.state, hidden: [...filter.hidden] }));
  } catch {
    // Without storage the filter lasts while the inbox is open.
  }
}

export type NotificationActivity = {
  at: number;
  id: string;
  notification: NotificationInboxRecord;
  /** The page the notice names: its database item when it names one (itemId), else its page. */
  page?: Page;
};

/** Whether a notice is a person property naming the reader, its line "Owner: @Ada" (notification_item_now.go). */
export function isPersonPropertyNotice(notification: NotificationInboxRecord) {
  return notification.kind === "mention" && notification.activityKey.startsWith("database-person:");
}

function timestamp(value: string) {
  const parsed = Date.parse(value);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : 0;
}

export function notificationActivities(
  notifications: NotificationInboxRecord[],
  pages: Page[],
  userId: string,
) {
  // A page in the trash still names its notices with its icon; the server keeps them listed.
  const pagesById = pageMapOf(pages);
  return notifications
    // Hide the person's own actions, but not a reminder they set for
    // themselves: the server delivers it to them on purpose, naming them as
    // its actor (a date mention makes one the same way), nor an automation's
    // message or word of its stopping, which an unnamed one sends as its maker's.
    // Mirror the server's own rule (notificationShownSQL) so the list matches the unread count.
    .filter((notification) => notification.actorId !== userId || notification.kind === "reminder"
      || notification.activityKey.startsWith("automation-notification:") || notification.activityKey.startsWith("automation-paused:"))
    // A notice about a database item names the item, not the page holding its
    // database; the server says which.
    .map<NotificationActivity>((notification) => ({
      at: timestamp(notification.occurredAt),
      id: `notification:${notification.id || notification.activityKey}`,
      notification,
      page: pagesById.get(notification.itemId || notification.pageId),
    }))
    .filter((activity) => activity.at > 0)
    .sort((left, right) => right.at - left.at || right.id.localeCompare(left.id));
}

/** Keeps the notifications whose kind the filter's "유형" leaves checked. */
export function filterInboxTypes(activities: NotificationActivity[], hidden: ReadonlySet<InboxType>) {
  return hidden.size === 0
    ? activities
    : activities.filter((activity) => !hidden.has(inboxTypeOf(activity.notification)));
}

export function groupNotificationActivities<T extends { at: number }>(
  activities: T[],
  sectionFor: (at: number) => string,
) {
  const groups: Array<{ section: string; items: T[] }> = [];
  for (const activity of activities) {
    const section = sectionFor(activity.at);
    const last = groups[groups.length - 1];
    if (last?.section === section) last.items.push(activity);
    else groups.push({ section, items: [activity] });
  }
  return groups;
}

/**
 * Leafen's own and an anonymous answer's profiles, which no account holds, so
 * no reading brings: they name themselves ("Leafen", "익명"), in the inbox and
 * in a page's updates alike.
 */
export function leafenOwnActorProfiles(): CommentActorProfile[] {
  return [LEAFEN_SYSTEM_USER_ID, LEAFEN_ANONYMOUS_USER_ID]
    .map((userId) => ({ userId, displayName: personName(userId), avatar: personAvatarValue(userId), revision: 0 }));
}

export function actorProfilesById(profiles: CommentActorProfile[]): Record<string, CommentActorProfile> {
  const byId: Record<string, CommentActorProfile> = Object.fromEntries(profiles.map((profile) => [profile.userId, profile]));
  for (const profile of leafenOwnActorProfiles()) byId[profile.userId] ??= profile;
  return byId;
}

/**
 * A share of the reader's given, changed or taken away (page_share_permission_notices.go):
 * "page-permission:<page>:<time>:<old role>:<new role>", the old role "" when it was given, the new "" when it went.
 */
const PAGE_PERMISSION_NOTICE = "page-permission:";

/** A member's request to let an app take guests by link, for the server's administrators: "app-guests-asked:<request>". */
const GUESTS_ASKED = "app-guests-asked:";
/** A person's request to let an app use another app, for them too: "app-link-asked:<request>", the other app's name its preview. */
const LINK_ASKED = "app-link-asked:";
/** A person's request to use an app that isn't given to them, for them too: "app-use-asked:<request>". */
const USE_ASKED = "app-use-asked:";
/** A person's request for a part of an app that is off, for them too: "app-door-asked:<request>", the part's name its preview. */
const DOOR_ASKED = "app-door-asked:";
/** Being put in a workspace of the messenger's by someone, or by a company group of the person's being connected to it (service_added_notices.go). */
const MESSENGER_ADDED = "messenger-added:";
const MESSENGER_GROUPED = "messenger-added-by-group:";

/** The request such a notification is about, "" for any other. */
export function guestAskIdOf(notification: NotificationInboxRecord) {
  const asked = [GUESTS_ASKED, LINK_ASKED, USE_ASKED, DOOR_ASKED].find((kind) => notification.activityKey.startsWith(kind));
  return notification.kind === "system" && asked ? notification.activityKey.slice(asked.length) : "";
}

const TEAMSPACE_JOIN_ASKED = "teamspace-join-request:";

/** The request to join a teamspace an owner's notice is about ("teamspace-join-request:<request>"), "" for any other. */
export function teamspaceJoinRequestIdOf(notification: NotificationInboxRecord) {
  return notification.kind === "system" && notification.activityKey.startsWith(TEAMSPACE_JOIN_ASKED)
    ? notification.activityKey.slice(TEAMSPACE_JOIN_ASKED.length) : "";
}

/** The key of the notice of an organization admin role given to the person: "organization-role-given:<role>:<when>" (organization_role_notices.go). */
const ORGANIZATION_ROLE_GIVEN = "organization-role-given:";

/** The admin role such a notice tells of, "" for any other. */
export function organizationRoleOf(notification: Pick<NotificationInboxRecord, "activityKey">) {
  return notification.activityKey.startsWith(ORGANIZATION_ROLE_GIVEN)
    ? notification.activityKey.slice(ORGANIZATION_ROLE_GIVEN.length).split(":")[0] : "";
}

/** Which of the filter's types a notification counts as. */
export function inboxTypeOf(notification: NotificationInboxRecord): InboxType {
  switch (notification.kind) {
    case "invite":
    case "access_request":
      return "permissions";
    case "comment":
      return "discussions";
    case "mention":
    case "reminder":
      return "mentions";
    case "page_edit":
    case "link":
      return "updates";
    default:
      // A deadline not to miss is Leafen's own reminder.
      if (notification.activityKey.startsWith("deadline:")) return "mentions";
      // Requests asked of the person — a page's access, an app someone asks for, a teamspace to join — are permission
      // requests, as are the answers to the person's own, and being added to a workspace, or given an organization's
      // role, is an invitation, as a page's is.
      if (["page-share-access:", "app-request:", GUESTS_ASKED, LINK_ASKED, USE_ASKED, DOOR_ASKED, "teamspace-join-", "workspace-member-added:", MESSENGER_ADDED, MESSENGER_GROUPED,
        PAGE_PERMISSION_NOTICE, ORGANIZATION_ROLE_GIVEN, "member-request-", "guest-request-"]
        .some((kind) => notification.activityKey.startsWith(kind))) return "permissions";
      return notification.activityKey.startsWith("automation-notification:") || notification.activityKey.startsWith("automation-paused:")
        ? "automations" : "workspace";
  }
}

/**
 * The inbox groups, by the calendar from the week's first day: what came
 * today, the rest of this week, last week, then everything earlier. There is no "yesterday": Saturday's went
 * under "지난주" on the Sunday.
 */
export function inboxSection(at: number, now: number, weekStart: 0 | 1): "today" | "thisWeek" | "lastWeek" | "earlier" {
  const start = new Date(now);
  start.setHours(0, 0, 0, 0);
  if (at >= start.getTime()) return "today";
  start.setDate(start.getDate() - ((start.getDay() - weekStart + 7) % 7));
  if (at >= start.getTime()) return "thisWeek";
  start.setDate(start.getDate() - 7);
  return at >= start.getTime() ? "lastWeek" : "earlier";
}

/**
 * How long ago: "8시간", then whole days ("2일")
 * until three days have passed, then the date. The workspace's
 * updates keep their days for a week (`relativeDays`).
 */
export function inboxAge(at: number, now: number, relativeDays = 3):
  | { unit: "now" }
  | { unit: "minutes" | "hours" | "days"; count: number }
  | { unit: "date" } {
  const minutes = Math.floor(Math.max(0, now - at) / 60_000);
  if (minutes < 1) return { unit: "now" };
  if (minutes < 60) return { unit: "minutes", count: minutes };
  if (minutes < 24 * 60) return { unit: "hours", count: Math.floor(minutes / 60) };
  if (minutes < relativeDays * 24 * 60) return { unit: "days", count: Math.floor(minutes / (24 * 60)) };
  return { unit: "date" };
}

/**
 * The page whose "알림 받기" a notification's bell sets: the database item it
 * names — a row's change names its row, though its page slot holds the page
 * holding its database (notification_item_now.go) — else its page. A database
 * it names keeps its page's, as before.
 */
export function noticeNotifyPageId(notification: NotificationInboxRecord) {
  return notification.itemId && notification.pageKind !== "database" ? notification.itemId : notification.pageId;
}

/** What Leafen tells of an app's management, to whoever manages it and to the administrators (internal/platform/managers_told.go): "app-manage-<kind>:<line>". */
const MANAGE_SENTENCES = [["given", "appManageGiven"], ["ended", "appManageEnded"], ["taken", "appManageTaken"], ["people", "appManagePeople"],
  ["version", "appManageVersion"], ["links", "appManageLinks"], ["audience", "appManageAudience"], ["removed", "appManageRemoved"], ["emptied", "appManageEmptied"],
  ["restored", "appManageRestored"], ["room", "appManageRoom"], ["backup", "appManageBackup"], ["address", "appManageAddress"], ["nobody", "appManageNobody"], ["returned", "appManageReturned"]] as const;

/** The sentence a notification's line reads as, by what it is about. */
export function inboxSentenceKey(notification: NotificationInboxRecord) {
  if (notification.kind === "system") {
    if (notification.activityKey.startsWith("page-share-access:")) return "pageAccess";
    if (notification.activityKey.startsWith("wiki-verification-expired:")) return "wikiExpired";
    if (notification.activityKey.startsWith("automation-notification:")) return "automation";
    if (notification.activityKey.startsWith("automation-paused:")) return "automationPaused";
    if (notification.activityKey.startsWith("app-revoked:")) return "appRevoked";
    if (notification.activityKey.startsWith("app-stopped:")) return "appStopped";
    // What was brought in by a link and Leafen's list took back since (shared_list_revoked.go).
    if (notification.activityKey.startsWith("bring-in-revoked:")) return "sharedRevoked";
    if (notification.activityKey.startsWith("app-calls-lost:")) return "appCallsLost";
    if (notification.activityKey.startsWith("app-later-missed:")) return "appLaterMissed";
    if (notification.activityKey.startsWith("app-later-held:")) return "appLaterHeld";
    // The day's mail of one app, or, naming none, of them all.
    if (notification.activityKey.startsWith("app-clock-back:")) return "appsClockBack";
    if (notification.activityKey.startsWith("app-times-held:")) return "appsTimesHeld";
    if (notification.activityKey.startsWith("app-mail-low:")) return notification.title ? "appMailLow" : "appsMailLow";
    if (notification.activityKey.startsWith("app-data-ready:")) return "appDataReady";
    if (notification.activityKey.startsWith("app-data-failed:")) return "appDataFailed";
    if (notification.activityKey.startsWith("app-notice:")) return "appNotice";
    if (notification.activityKey.startsWith(GUESTS_ASKED)) return "appGuestsAsked";
    if (notification.activityKey.startsWith("app-guests-allowed:")) return "appGuestsAllowed";
    if (notification.activityKey.startsWith("app-guests-declined:")) return "appGuestsDeclined";
    if (notification.activityKey.startsWith(LINK_ASKED)) return "appLinkAsked";
    if (notification.activityKey.startsWith("app-link-allowed:")) return "appLinkAllowed";
    if (notification.activityKey.startsWith(DOOR_ASKED)) return "appDoorAsked";
    if (notification.activityKey.startsWith("app-door-allowed:")) return "appDoorAllowed";
    if (notification.activityKey.startsWith("app-door-declined:")) return "appDoorDeclined";
    if (notification.activityKey.startsWith("app-link-declined:")) return "appLinkDeclined";
    if (notification.activityKey.startsWith("app-link-lost:")) return "appLinkLost";
    if (notification.activityKey.startsWith(USE_ASKED)) return "appUseAsked";
    if (notification.activityKey.startsWith("app-use-allowed:")) return "appUseAllowed";
    if (notification.activityKey.startsWith("app-use-declined:")) return "appUseDeclined";
    const managed = MANAGE_SENTENCES.find(([kind]) => notification.activityKey.startsWith(`app-manage-${kind}:`));
    if (managed) return managed[1];
    if (notification.activityKey.startsWith("app-updated:")) return "appUpdated";
    if (notification.activityKey.startsWith("app-update-failed:")) return "appUpdateFailed";
    if (notification.activityKey.startsWith("app-request:")) return "appRequest";
    if (notification.activityKey.startsWith("app-request-approved:")) return "appRequestApproved";
    if (notification.activityKey.startsWith("app-request-declined:")) return "appRequestDeclined";
    if (notification.activityKey.startsWith("deadline:")) return "deadline";
    if (notification.activityKey.startsWith(TEAMSPACE_JOIN_ASKED)) return "teamspaceJoinRequest";
    if (notification.activityKey.startsWith("teamspace-join-approved:")) return "teamspaceJoinApproved";
    if (notification.activityKey.startsWith("workspace-member-added:")) return "workspaceAdded";
    if (notification.activityKey.startsWith(ORGANIZATION_ROLE_GIVEN)) return "organizationRoleGiven";
    if (notification.activityKey.startsWith("member-request-approved:")) return "memberRequestApproved";
    if (notification.activityKey.startsWith("member-request-declined:")) return "memberRequestDeclined";
    if (notification.activityKey.startsWith("guest-request-approved:")) return "guestRequestApproved";
    if (notification.activityKey.startsWith("guest-request-declined:")) return "guestRequestDeclined";
    if (notification.activityKey.startsWith(MESSENGER_ADDED)) return "messengerAdded";
    if (notification.activityKey.startsWith(MESSENGER_GROUPED)) return "messengerAddedByGroup";
    if (notification.activityKey.startsWith("agent-reconnect:")) return "agentReconnect";
    if (notification.activityKey.startsWith("address-quick-changed:")) return "quickAddressChanged";
    if (notification.activityKey.startsWith("address-cut:")) return "addressCut";
    if (notification.activityKey.startsWith("address-start-unreached:")) return "startAddressUnreached";
    if (notification.activityKey.startsWith("address-changed:")) return "addressChanged";
    // A take link that stopped for what came to be in what it shares (take_links_told.go).
    if (notification.activityKey.startsWith("take-link-stopped:")) return "takeLinkStopped";
    if (notification.activityKey.startsWith("address-move-soon:")) return "addressMoveSoon";
    if (notification.activityKey.startsWith("address-move-ended:")) return "addressMoveEnded";
    if (notification.activityKey.startsWith("address-certificate:")) return "addressCertificate";
    if (notification.activityKey.startsWith("takeover-without:")) return "takeoverWithout";
    if (notification.activityKey.startsWith("takeover-changes-left:")) return "takeoverChangesLeft";
    if (notification.activityKey.startsWith("takeover-untold:")) return "takeoverUntold";
    if (notification.activityKey.startsWith("standby-held:")) return "standbyHeld";
    if (notification.activityKey.startsWith("replica-refilled:")) return "replicaRefilled";
    if (notification.activityKey.startsWith("replica-lost:")) return "replicaLost";
    if (notification.activityKey.startsWith("server-disk:")) return "serverDisk";
    if (notification.activityKey.startsWith("server-files-disk:")) return "serverFilesDisk";
    if (notification.activityKey.startsWith("undo-held:")) return "undoHeld";
    if (notification.activityKey.startsWith("accounts-unplaced:")) return "accountsUnplaced";
    // Made a server administrator, or handed the server's ownership (server_role_notices.go).
    if (notification.activityKey.startsWith("server-administrator:")) return "serverAdministrator";
    if (notification.activityKey.startsWith("server-owner:")) return "serverOwner";
    if (notification.activityKey.startsWith("sign-in-return:")) return "signInReturn";
    if (notification.activityKey.startsWith(PAGE_PERMISSION_NOTICE)) return "permission";
    return "system";
  }
  // A comment that begins a suggested edit reads as a suggestion; the
  // server sends what it suggests (suggestion_thread_words.go).
  if ((notification.kind === "comment" || notification.kind === "mention") && notification.suggestion) return "suggestion";
  // A comment that mentions the reader reads as a comment; "나를 멘션함" is for a mention in a page's text.
  if (notification.kind === "mention" && notification.commentId) return "comment";
  // A followed database row's property change says it updated a property, its changes under it (InboxPropertyChanges).
  if (notification.kind === "page_edit" && notification.changes?.length) return "propertyEdit";
  // A guest's request names the page and who it asks for; a member's request to add someone names the
  // workspace, the address its title (access_request_guest_notices.go, access_request_member_notices.go).
  if (isGuestRequestNotice(notification)) return "guestRequest";
  if (notification.kind === "access_request" && isWorkspaceNotice(notification)) return "memberRequest";
  return {
    comment: "comment", mention: "mention", invite: "invite", access_request: "accessRequest",
    reminder: "reminder", link: "link", page_edit: "pageEdit",
  }[notification.kind] ?? "system";
}

/**
 * Whether a notification is about an app, an outside service or the person's
 * agents rather than a page (its page slot holds "app:<install>",
 * "service:<service>" or "agents:…").
 */
export function isAppNotice(notification: NotificationInboxRecord) {
  return notification.pageId.startsWith("app:") || notification.pageId.startsWith("service:") || notification.pageId.startsWith("agents:");
}

/**
 * Whether a notification is about something other than a page: an app's, a
 * service's, the agents', a teamspace's ("teamspace:<id>") or a workspace's
 * ("workspace:<id>") or a share of the reader's ("page-permission:<id>"), which names its page though it is closed to them.
 */
export function isPagelessNotice(notification: NotificationInboxRecord) {
  return isAppNotice(notification) || notification.pageId.startsWith("teamspace:") || isWorkspaceNotice(notification)
    || notification.pageId.startsWith(PAGE_PERMISSION_NOTICE);
}

/** The roles of a share of the reader's given, changed or taken away (PAGE_PERMISSION_NOTICE): from "" given, to "" taken; null for any other notice. */
export function permissionChangeOf(notification: NotificationInboxRecord) {
  if (notification.kind !== "system" || !notification.activityKey.startsWith(PAGE_PERMISSION_NOTICE)) return null;
  const [from = "", to = ""] = notification.activityKey.split(":").slice(3);
  return from || to ? { from, to } : null;
}

/** Whether a notification is about the workspace itself, as being added to it ("workspace:<id>"). */
export function isWorkspaceNotice(notification: NotificationInboxRecord) {
  return notification.pageId.startsWith("workspace:");
}

/**
 * Where opening a notification goes: its target, except that one naming only
 * a window opened over the page (a teamspace's settings) opens it over the
 * page on screen, and one naming the bare root, which is the service
 * chooser, opens the pages' start, where the inbox is.
 */
export function inboxOpenHref(target: string, current: URL) {
  if (target === "/") return PAGES_PATH;
  if (!target.startsWith("/?")) return target;
  const asked = new URLSearchParams(target.slice(2));
  if (!asked.has("teamspace-settings")) return target;
  const next = new URL(current.href);
  for (const [key, value] of asked) next.searchParams.set(key, value);
  return `${next.pathname}${next.search}${next.hash}`;
}

const ACCESS_REQUEST = "access-request:", GUEST_REQUEST = "access-request:guest:";

/**
 * Whether a notification is of a request to bring someone onto a page whom only the workspace's owners may let in:
 * a guest, or a restricted member (access_request_guest_notices.go). It names the workspace, the page's title its
 * title and who it asks for its line.
 */
export function isGuestRequestNotice(notification: NotificationInboxRecord) {
  return notification.kind === "access_request" && notification.activityKey.startsWith(GUEST_REQUEST);
}

/** The request an access request's notification is about. */
export function accessRequestIdOf(notification: NotificationInboxRecord) {
  if (notification.kind !== "access_request") return "";
  if (notification.activityKey.startsWith(GUEST_REQUEST)) return notification.activityKey.slice(GUEST_REQUEST.length);
  return notification.activityKey.startsWith(ACCESS_REQUEST) ? notification.activityKey.slice(ACCESS_REQUEST.length) : "";
}


/**
 * The page a line standing for comments on two discussions or more opens,
 * with the top bar's "토론" list: its target
 * without the comment it names; null for any other line.
 */
export function inboxDiscussionsPage(notification: NotificationInboxRecord) {
  const path = notification.target.split("#")[0];
  const part = pagesPageAt(path);
  if ((notification.discussions ?? 0) < 2 || part === null) return null;
  try {
    const pageId = decodeURIComponent(part.split(/[/?]/u)[0]);
    return pageId ? { path, pageId } : null;
  } catch {
    return null;
  }
}
