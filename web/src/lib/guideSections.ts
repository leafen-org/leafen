import { leafenDocsUrl } from "./legalLinks";

/**
 * Where each help row, "?" and "ⓘ" of the screens leads: the chapter of
 * Leafen's own guide (docs/guide) that answers it, at its section. A screen
 * names its place; the chapter and the section are written here alone, so a
 * chapter that moves is followed in one line.
 */
const GUIDE_SECTIONS = {
  /** The foot of a database's menus, "데이터베이스 사용법". */
  databases: "databases.md#what-a-database-is",
  /** The share window's "공유 기능 사용법" and a phone's share sheet "?". */
  sharing: "sharing-and-permissions.md#the-share-menu",
  /** A touch screen's invite step. */
  invite: "sharing-and-permissions.md#share-with-someone",
  /** The automations panel's head. */
  automations: "automations-and-buttons.md",
  /** The trash window's foot and a phone's trash sheet head. */
  trash: "trash.md",
  /** The new teamspace window, and a teamspace's security tab. */
  teamspaces: "workspaces-and-members.md#teamspaces",
  /** The date picker's foot: a date's reminders. */
  reminders: "properties.md#date-date",
  /** The band over a template being edited, and the templates' menu head. */
  templates: "database-templates.md",
  /** A view's grouping settings. */
  grouping: "views.md#group",
  /** A data source's property list in the view settings. */
  properties: "properties.md",
  /** The view settings' data source management. */
  dataSources: "databases.md#data-sources",
  /** A relation's settings, and the new relation window. */
  relations: "relations-and-rollups.md#add-a-relation",
  /** A rollup's settings. */
  rollups: "relations-and-rollups.md#add-a-rollup",
  /** A formula's settings. */
  formulas: "formulas.md",
  /** A chart's view settings, its layout screen and a new chart's window. */
  charts: "views.md#chart-chart",
  /** A form's settings. */
  forms: "forms.md",
  /** The plate of a video this device can't play. */
  video: "editor-blocks.md#video-video",
  /** The plate of an embed that won't load. */
  embeds: "editor-blocks.md#embed-embed",
  /** The CSV import window's first step. */
  importing: "moving-from-notion.md#import-files",
  /** The publish tab's line on what publishing makes. */
  sites: "sharing-and-permissions.md#publish-to-the-web",
  /** The share window's page-level rules of a database. */
  databaseRules: "sharing-and-permissions.md#database-rules",
  /** The window that turns a database into a task database. */
  tasks: "sprints.md#task-databases",
  /** A task database's sprint settings. */
  sprints: "sprints.md#sprint-settings",
  /** A webhook action's address, in an automation or a button. */
  webhooks: "automations-and-buttons.md#actions",
  /** The settings' People line, and the foot of a member's role menu. */
  roles: "workspaces-and-members.md#roles",
  /** Who adds members by their email's domain, in the general settings. */
  allowedDomains: "workspaces-and-members.md#adding-members",
  /** The danger zone's workspace deletion. */
  deleteWorkspace: "workspaces-and-members.md#workspaces",
  /** A whole workspace's export, in the general settings. */
  exporting: "exporting.md#export-a-workspace",
  /** Page views: the settings' Analytics, the general switch, a page's analytics panel and one's view history. */
  analytics: "pages.md#analytics",
  /** The notification settings. */
  notifications: "favorites-recents-and-notifications.md#notification-settings",
  /** The settings' Agents line. */
  agents: "agents.md#connect-an-agent",
  /** The settings' Connections line: outside services agents use through Leafen. */
  services: "agents.md#outside-services",
  /** The identity settings: managed users and single sign-on. */
  identity: "organization-and-audit.md#identity-domains-single-sign-on-and-scim",
  /** A property's access rules. */
  propertyAccess: "properties.md#property-access",
  /** A developer connection's token, beside the guide: the developers' chapter. */
  connections: "../developers.md#choose-how-to-connect",
  /** A developer connection's webhooks. */
  connectionWebhooks: "../developers.md#react-to-changes",
  /** The API versions a webhook's events are written in. */
  apiVersions: "../developers.md",
  /** A paste refused for its size: what one paste, upload or import takes. */
  limits: "limits.md",
} as const;

export type GuidePlace = keyof typeof GUIDE_SECTIONS;

/** The types whose settings end with a help row, and the place each opens. */
const PROPERTY_GUIDES: Partial<Record<string, GuidePlace>> = { relation: "relations", rollup: "rollups", formula: "formulas" };

/** The help row a property's settings end with, by its type; none for most types. */
export function propertyGuidePlace(type: string): GuidePlace | undefined {
  return PROPERTY_GUIDES[type];
}

/** The address of the guide's section that answers a place's help; one written from "../" lies beside the guide. */
export function guideSectionUrl(place: GuidePlace): string {
  const section: string = GUIDE_SECTIONS[place];
  return leafenDocsUrl(section.startsWith("../") ? section.slice(3) : `guide/${section}`);
}
