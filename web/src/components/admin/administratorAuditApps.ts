import type { TFunction } from "i18next";
import type { AdministratorAuditApp, AdministratorAuditEvent } from "../../administratorWire.generated";
import { listed } from "@/lib/sentenceGap";
import { displayDateTime } from "@/lib/displayDate";
import { fromTo } from "../../../../shared-web/src/fromTo";
import type { AppChange, AppPart } from "./platformAsks.generated";

/**
 * A line of the server's audit log about an installed app, or about every app
 * at once (internal/account/administered.go): what was done to which app, by
 * whom, and what changed from what to what. Its words are those the app's
 * install and its line in Server admin › Apps say the same things in.
 */

/** One detail of a line: its words, and the names in it someone else chose, which are drawn as names and never read as Leafen's words. */
export type AuditAppDetail = readonly [key: string, value: string | { names: readonly string[] }];

const words = (key: string) => `serverConsole:apps.${key}`;

/** What each kind of line is called; a kind that goes two ways by what it became. */
const LABELS: Record<AppChange, string | ((to: string, from: string) => string)> = {
  app_installed: "auditAppInstalled",
  app_updated: (to, from) => (to === from ? "auditAppReinstalled" : "auditAppUpdated"),
  app_state: (to) => (to === "running" ? "auditAppTurnedOn" : "auditAppStopped"),
  app_removed: "auditAppRemoved",
  app_brought_back: "auditAppRestored",
  app_data_deleted: "auditAppDataDeleted",
  app_data_taken: (to) => (to === "downloaded" ? "auditAppDataDownloaded" : "auditAppDataExported"),
  app_audience: "auditAppAudience",
  app_managers: "auditAppManagers",
  app_door: (to) => (to === "on" ? "auditAppPartOn" : to === "kept_off" ? "auditAppPartKeptOff" : "auditAppPartOff"),
  app_guests: "auditAppGuests",
  app_link: (to) => (to === "on" ? "auditAppLinkOn" : "auditAppLinkOff"),
  app_setting: "auditAppAddress",
  app_certificate: "auditAppCertificate",
  app_secret: "auditAppSecret",
  app_account: "auditAppAccount",
  app_login: "auditAppLogin",
  app_login_return: "auditAppLoginReturn",
  app_hook_secret: "auditAppHookSecret",
  app_hook_address: (to) => (to === "off" ? "auditAppHookAddressRemoved" : "auditAppHookAddress"),
  app_hook_addresses_removed: "auditAppHookAddressesRemoved",
  app_hook_administrators: "auditAppHookAdministrators",
  app_credentials: "auditAppCredentials",
  app_credentials_taken_back: "auditAppCredentialsRevoked",
  app_logins_again: "auditAppLoginsAgain",
  app_endpoint: "auditAppEndpoint",
  app_endpoint_short: "auditAppEndpointShort",
  app_embed_site: (to) => (to ? "auditAppEmbedSite" : "auditAppEmbedSiteGone"),
  app_schedule: "auditAppSchedule",
  app_endpoint_limits: "auditAppEndpointLimits",
  app_guest_link_revoked: "auditAppGuestLinkRevoked",
  app_ask_declined: "auditAppAskDeclined",
  app_room_restored: "auditAppRoomRestored",
  app_changed: "auditAppChanged",
  apps_guests_blocked: words("platform.guestBlockTitle"),
  apps_outside_closed: words("platform.outsideClosedTitle"),
  apps_through_server: words("strict.title"),
  apps_unsigned: words("unsigned.title"),
  apps_self_update: words("autoUpdate.title"),
  apps_mails_a_day: words("platform.mail.perDay"),
  apps_contact: "auditAppsContact",
  apps_later: "auditAppsLater",
  apps_home_screen: words("homeScreen.title"),
  apps_package_limit: words("packageLimit.title"),
  apps_catalog: (to) => (to ? "auditAppsCatalogAdded" : "auditAppsCatalogRemoved"),
};

/** The parts of an app an administrator opens or leaves shut, each by its name. */
const PARTS: Record<AppPart, string> = {
  "uses.pages": words("platform.services.pages"),
  "uses.pages.change": "auditAppPart.pagesChange",
  "uses.messenger": words("platform.services.messenger"),
  "uses.drive": words("platform.services.drive"),
  "uses.apps": words("platform.links.short"),
  forApps: "auditAppPart.forApps",
  share: "auditAppPart.share",
  agent: "auditAppPart.agent",
  pages: "auditAppPart.pages",
  drive: "auditAppPart.drive",
  files: words("platform.askHead.files"),
  units: "auditAppPart.units",
  "people.byEmail": "auditAppPart.peopleByEmail",
  plugins: "auditAppPart.plugins",
  notices: "auditAppPart.notices",
  schedules: "auditAppPart.schedules",
  jobs: words("platform.laterTitle"),
  longRunning: "auditAppPart.longRunning",
  kv: "auditAppPart.kv",
  tables: "auditAppPart.tables",
  events: "auditAppPart.events",
  "network.relay": "auditAppPart.relay",
  "network.emails": "auditAppPart.emails",
  "network.sockets": "auditAppPart.sockets",
  "network.oauth": "auditAppPart.oauth",
  "network.direct": "auditAppPart.direct",
  "network.web": "auditAppPart.web",
  "network.webHttp": "auditAppPart.webHttp",
  "network.hooks": "auditAppPart.hooks",
  "network.outside": "auditAppPart.outside",
  "network.mail": "auditAppPart.mail",
  webhooks: "auditAppPart.webhooks",
  endpoints: words("platform.endpointsTitle"),
  credentials: words("credentials.title"),
  realtime: "auditAppPart.rooms",
  "realtime.webrtc": "auditAppPart.webrtc",
  "realtime.keep": words("platform.rooms.title"),
  guests: words("platform.inviteLinks"),
  "guests.byAddress": "auditAppPart.guestsByAddress",
  "guests.actions": "auditAppPart.guestActions",
  "guests.files": "auditAppPart.guestFiles",
  "device.camera": words("platform.device.camera"),
  "device.microphone": words("platform.device.microphone"),
  "device.geolocation": words("platform.device.geolocation"),
  "device.fullscreen": words("platform.device.fullscreen"),
  "device.clipboard-write": words("platform.device.clipboard-write"),
  "device.screen-wake-lock": words("platform.device.screen-wake-lock"),
  "device.compute": words("platform.device.compute"),
};

const GUESTS: Record<string, string> = {
  off: words("platform.inviteLinksOff"), links: words("platform.inviteLinksOn"), address: words("platform.inviteLinksAddress"),
};

/** What became of a thing the administrator gives an app. */
const GIVEN: Record<string, string> = { on: "auditAppGiven", changed: "auditAppGivenAgain", off: "auditAppCleared" };

/** Why the server stopped an app by itself. */
const STOPPED: Record<string, string> = { refused: "auditAppStoppedRefused", revoked: "auditAppStoppedRevoked", emergency: words("status.emergency") };

const isAppChange = (action: string): action is AppChange => Object.hasOwn(LABELS, action);

/** Whether a line is about the apps. */
export const isAppAudit = (event: Pick<AdministratorAuditEvent, "kind" | "action">) => event.kind === "settings" && (isAppChange(event.action) || /^apps?_/u.test(event.action));

/** The key of what a line about the apps is called; one a newer server keeps, an app's change. */
export function appAuditLabelKey(event: AdministratorAuditEvent): string {
  const label = isAppChange(event.action) ? LABELS[event.action] : "auditAppChanged";
  return typeof label === "string" ? label : event.app ? label(event.app.to ?? "", event.app.from ?? "") : label(event.toValue, event.fromValue);
}

const partName = (part: string, t: TFunction) => (Object.hasOwn(PARTS, part) ? t(PARTS[part as AppPart]) : part);

/** Who may use an app, or manages it, as a line keeps it: everyone, or how many people and groups, with how many came and went. */
function whoText(who: string, t: TFunction, plugin = false): string {
  if (who === "everyone") return t(plugin ? "auditAppEveryone" : words("platform.everyone"));
  if (who === "guests") return t(words("platform.everyoneAndGuests"));
  if (who === "off") return t("auditAppNoOne");
  const counts = /^people:(\d+) groups:(\d+)(?: \+(\d+) -(\d+))?$/u.exec(who);
  if (!counts) return who;
  const [people, groups] = [Number(counts[1]), Number(counts[2])];
  const chosen = [...(people || !groups ? [t("auditAppPeople", { count: people })] : []), ...(groups ? [t("auditAppGroups", { count: groups })] : [])];
  const moved = counts[3] ? ` (${t("auditCompanyGroupCounts", { came: counts[3], went: counts[4] })})` : "";
  return listed(chosen) + moved;
}

const onOff = (value: string, t: TFunction) => t(value === "on" ? "auditSettingOn" : "auditSettingOff");

function changeDetails(event: AdministratorAuditEvent, about: AdministratorAuditApp | undefined, t: TFunction): AuditAppDetail[] {
  const from = about ? about.from ?? "" : event.fromValue, to = about ? about.to ?? "" : event.toValue;
  const of: AuditAppDetail[] = about?.of?.length ? [["auditDetailName", { names: about.of }]] : [];
  const other: AuditAppDetail[] = about?.of?.length ? [["auditDetailOtherApp", { names: about.of.slice(0, 1) }]] : [];
  const turned: AuditAppDetail = ["auditDetailChange", fromTo(onOff(from, t), onOff(to, t))];
  switch (isAppChange(event.action) ? event.action : "app_changed") {
    case "app_installed":
      return about?.who ? [["auditDetailWho", whoText(about.who, t)]] : [];
    case "app_data_taken": {
      const [part, all] = from.split("/");
      return all ? [["auditDetailTarget", t(words("platform.export.part"), { part, of: all })]] : [];
    }
    case "app_state":
      return STOPPED[to] ? [["accountHistory.reason", t(STOPPED[to])]] : [];
    case "app_audience":
    case "app_managers":
      return [...(about?.of?.length ? [["auditDetailOrganization", { names: about.of }] as AuditAppDetail] : []),
        ["auditDetailChange", fromTo(...[...(from ? [from] : []), to].map((who) =>
          (event.action === "app_managers" && who === "off" ? t(words("platform.managers.administrators")) : whoText(who, t, about?.plugin))))]];
    case "app_guests":
      return [["auditDetailChange", fromTo(...[from, to].map((each) => (GUESTS[each] ? t(GUESTS[each]) : each)))]];
    case "app_link":
      return [...other, ...((about?.of?.length ?? 0) > 1 ? [["auditDetailActions", { names: about!.of!.slice(1) }] as AuditAppDetail] : [])];
    case "app_setting":
    case "app_certificate":
    case "app_secret":
    case "app_account":
    case "app_login":
    case "app_hook_secret":
    case "app_hook_address":
    case "app_login_return":
      return [...of, ...(GIVEN[to] ? [["auditDetailOutcome", t(GIVEN[to])] as AuditAppDetail] : [])];
    case "app_logins_again":
      return [...of, ...(to ? [["auditDetailOutcome", t("auditAppCredentialsCount", { count: Number(to) || 0 })] as AuditAppDetail] : [])];
    case "app_credentials_taken_back":
    case "app_hook_addresses_removed":
      return to ? [["auditDetailOutcome", t("auditAppCredentialsCount", { count: Number(to) || 0 })]] : [];
    case "app_schedule":
      return [...of, to === "zone" ? ["auditDetailOutcome", t("auditAppScheduleZone")] : turned];
    case "app_endpoint":
    case "app_hook_administrators":
    case "app_credentials":
      return [...of, turned];
    case "app_endpoint_short":
      return [...of, ["auditDetailChange", fromTo(...[from, to].map((name) => (name ? `/${name}` : t("auditAppShortNone"))))]];
    case "app_ask_declined":
      return [["auditDetailAsked", to === "use" ? t("auditAppAskedUse") : to === "guests" ? t(PARTS.guests) : to === "app" ? t("auditAppAskedApp") : partName(to, t)], ...(to === "app" ? other : of)];
    case "app_room_restored":
      return [["auditDetailRoom", { names: [to] }], ["auditDetailCopy", displayDateTime(from)]];
    case "apps_guests_blocked":
    case "apps_outside_closed":
    case "apps_through_server":
    case "apps_unsigned":
    case "apps_self_update":
    case "apps_home_screen":
      return [turned];
    case "app_embed_site":
    case "apps_catalog":
      return [["auditDetailName", { names: [to || from] }]];
    case "apps_package_limit":
    case "apps_mails_a_day":
      return [["auditDetailChange", fromTo(from, to)]];
    case "apps_later":
      return [["auditDetailOutcome", t(to === "on" ? words("platform.laterRun") : words("platform.laterLeave"))]];
    default:
      return [];
  }
}

/** Which app a line is about: its name, and its version then. */
export const appNamed = (about: AdministratorAuditApp, version = about.version): AuditAppDetail[] =>
  [[about.plugin ? "auditDetailPlugin" : "auditDetailApp", { names: [about.name] }], ...(version ? [["auditDetailVersion", version] as AuditAppDetail] : [])];

/** The details of a line about the apps, after who did it. */
export function appAuditDetails(event: AdministratorAuditEvent, t: TFunction): AuditAppDetail[] {
  const about = event.app;
  if (event.action === "app_room_restored" && !about) return [["auditDetailTarget", { names: [event.toValue] }], ["auditDetailCopy", displayDateTime(event.fromValue)]];
  const details = about ? appNamed(about, event.action === "app_updated" ? fromTo(...new Set([about.from ?? "", about.to ?? ""])) : about.version) : [];
  details.push(...changeDetails(event, about, t));
  if (about?.opened?.length) details.push(["auditDetailOpened", listed(about.opened.map((part) => partName(part, t)))]);
  if (about?.shut?.length) details.push(["auditDetailShut", listed(about.shut.map((part) => partName(part, t)))]);
  return details;
}
