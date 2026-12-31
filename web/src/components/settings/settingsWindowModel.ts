import type { AccountSettingsSection } from "@/components/account/AccountSettingsPage";
import type { ImportDestination, ImportSource } from "@/components/import/ImportDialog";
import { PAGES_PATH, routeInfoFromPath } from "@/lib/router";
import { rootPagesPath } from "@/lib/pagesAddressSpace.mjs";
import { listInParts, type ListPart } from "../../../../shared-web/src/menuOrder";
import { placeHere } from "../../../../shared-web/src/placeHere";
import {
  SERVER_ADMIN_LINE,
  isServerAdminSection,
  serverAdminHref,
  serverAdminSectionNamed,
  serverAdminSections,
  type ServerAdminSection,
} from "@/components/serverAdmin/serverAdminModel";

// The settings window holds, in its parts (SETTINGS_PARTS), the person's own
// sections, the workspace's and what administers it, and for the server's
// administrators one line leading to
// the server management page, which holds the server's own sections apart
// (components/serverAdmin).

export type ServerSettingsSection = ServerAdminSection;

const ACCOUNT_AND_WORKSPACE_SECTIONS = [
  "account", "preferences", "notifications", "servers",
  "general", "people", "sidebar", "import", "analytics", "usage",
  "integrations", "connections", "verified-pages", "public-pages", "emoji", "developer",
  "teamspaces", "sharing-security", "identity", "enterprise", "organization",
  "requests",
] as const;

/**
 * A section of the window, its line leading to the server management page,
 * or one of that page's sections, which a request for the window names and
 * the page opens at (serverAdminAddress) — the window never shows them.
 */
export type SettingsSection = typeof ACCOUNT_AND_WORKSPACE_SECTIONS[number] | typeof SERVER_ADMIN_LINE | ServerSettingsSection;

/** Every section of the window, by the name an address may give it. */
const SETTINGS_SECTIONS: ReadonlySet<string> = new Set<string>([...ACCOUNT_AND_WORKSPACE_SECTIONS, SERVER_ADMIN_LINE]);

/** The parts of the window's list, by the names of common's menuParts. */
export type SettingsGroupId = "me" | "team" | "workspace" | "outside" | "server";

export type SettingsWindowState = {
  section: SettingsSection;
  /** The people section opens with its invitation form, as "멤버 초대" does. */
  invite?: boolean;
  /** The app catalog opens this catalog app's review ("catalog/app"), as "설치" on the apps page asks. */
  appInstall?: string;
  /** The app catalog, or 조직's Apps, opens at this installed app's row, as "사용할 사람 정하기" on the apps page asks. */
  appRow?: string;
  /** The part of the section it opens at (its data-settings-part), as a link to it asks. */
  part?: string;
  /** The rows it lights as it opens, by title, as a found row is, as the landing page's "페이지 변경하기" asks. */
  lit?: string[];
  /** Import puts files in this page, as a page's own "가져오기" asks. */
  importPlace?: ImportDestination;
  /** Import opens at this source, as a new workspace's "리펜에서" asks. */
  importSource?: ImportSource;
  /** Import opens at this tool's card ("<app id>:<key>") with its window over it, or at an app's cards ("<app id>"), as the app's own page asks. */
  importTool?: string;
  /** Import opens over it the window of what was imported by a link, by the import's ID, as the notice that it is done asks. */
  importedByLink?: string;
  /**
   * Notion's window was asked for by an agent (its `import_screen` link, `leafen setup notion`): it opens at the token;
   * or it comes back at the token's step from Notion's token page, the way it was come to (notionTokenStepReturn.ts).
   */
  importArrival?: "agent" | "token" | "direct";
  /** The account's email page, over the account's section. */
  email?: boolean;
  /** The step of the tab's history a phone's screen is on: how many from the page, and where the screen was left (settingsSteps.ts). */
  step?: { depth: number; place?: SettingsPlace };
};

/** Where a phone's screen was left: how far under its top the part last begun was, or its scroll where it has no part. */
export type SettingsPlace = { part?: string; at: number };

/** The person's own sections, which a phone lays on one long screen (SettingsPhoneScreen.tsx). */
export const PHONE_SETTINGS_SECTIONS: readonly AccountSettingsSection[] = ["account", "preferences", "notifications", "servers"];

/**
 * The parts of 조직 a person sees: those of the organization's settings
 * their admin roles cover, or, for a workspace's owner with none of those
 * roles, that workspace's lines of the organization's audit log alone.
 */
export type OrganizationParts = {
  /** The person reads the organization's settings by an admin role of theirs, an owner's included. */
  admin: boolean;
  /** Its name and the person's role in it, which any admin role reads. */
  name: boolean;
  /** The person owns it: they rename it, which others only read. */
  owner: boolean;
  /** Its members and groups. */
  people: boolean;
  /** Its admin roles and who holds them, which its owner gives (the organization module's). */
  roles: boolean;
  /** Its audit log: all of it, or the lines of the workspace the person owns. */
  audit: "organization" | "workspace" | null;
  /** How long its analytics are kept. */
  analytics: boolean;
  /** Its workspaces and the apps it uses, each a tab of its own beside the rest: its owner's and every admin role's. */
  directory: boolean;
};

/** What the signed-in person may see; null while it is still being read. */
export type SettingsAccess = {
  /** A workspace the person is in, a member or a guest (`guest`). */
  workspace: boolean;
  /**
   * A restricted member, who has no "연결" or developer settings,
   * but has 에이전트: their agents work as they do, and are seen and disconnected there.
   */
  restricted?: boolean;
  /**
   * A guest of the workspace, whose workspace items are 일반 and 가져오기
   * alone: 가져오기 brings files into a database shared with them
   * to edit, and 일반 is where they leave the workspace. A
   * guest's agent connects, working on the pages shared with them, so their
   * features are 에이전트 alone, where they connect it, see it and disconnect
   * it — the place every way an agent connects names.
   */
  guest?: boolean;
  canManage: boolean;
  canUseImports: boolean;
  canViewEnterprise: boolean | null;
  /**
   * The organization's security and identity items, which are the IT admin's;
   * whether the person owns the organization, whose
   * sign-in rows 보안 shows its owner alone; and the organization's name,
   * which its items say under their title (one person may run several).
   */
  enterpriseItems: { security: boolean; identity: boolean; owner?: boolean; organization?: string };
  canReadOrganization: boolean | null;
  /** What 조직 shows the person, which its line and its search follow; absent while that is read. */
  organizationParts?: OrganizationParts | null;
  /** The person manages the organization's billing, its owner or a billing admin: 사용량 shows the organization's usage and storage limit. */
  organizationBilling?: boolean;
  administrator: boolean;
  /** Whether the server management page shows its apps: the server has the app platform, or says why not (a certified build has none). */
  appPlatform?: boolean;
  /**
   * A touch screen wider than a phone, whose list has no 이모지 (one is added from the emoji picker), and no 요청, which is
   * a "요청" tab of its 멤버 page there (WorkspacePeopleSection), an address asking for it opening that tab. One
   * item stays: 가져오기, which a page's and
   * "/가져오기"'s import open, the tablet's only way in.
   */
  touchList?: boolean;
  /** The signed-in person, whose own state a row may follow (the first run's steps left for later). */
  userId?: string;
  /** The person's workspaces are still being read: an address opened the window as the product started. */
  workspacePending?: boolean;
};

export type SettingsGroup = { id: SettingsGroupId; sections: SettingsSection[] };

/**
 * The window's list, widening as what a section reaches: the person, the
 * people they work with, the workspace, what it is joined to outside, then
 * its security and the server.
 */
const SETTINGS_PARTS = [
  { title: "me", items: ["account", "preferences", "sidebar", "notifications", "servers"] },
  { title: "team", items: ["people", "requests", "teamspaces"] },
  { title: "workspace", items: ["general", "emoji", "public-pages", "verified-pages", "usage", "analytics"] },
  { title: "outside", items: ["connections", "integrations", "import", "developer"] },
  { title: "server", items: ["sharing-security", "identity", "enterprise", "organization", SERVER_ADMIN_LINE] },
] as const satisfies readonly ListPart<SettingsSection, SettingsGroupId>[];

// A section added to the window is given its part here first: one left out doesn't compile.
type AllPlaced<Left extends never> = Left;
export type EverySettingsSectionPlaced = AllPlaced<Exclude<typeof ACCOUNT_AND_WORKSPACE_SECTIONS[number], typeof SETTINGS_PARTS[number]["items"][number]>>;

/** The parts of the window's list with the sections the person may see. */
export function settingsGroups(access: SettingsAccess): SettingsGroup[] {
  return listInParts<SettingsSection, SettingsSection, SettingsGroupId>(SETTINGS_PARTS, sectionsShown(access), (section) => section)
    .flatMap(({ title, rows }) => title ? [{ id: title, sections: rows }] : []);
}

function sectionsShown(access: SettingsAccess): SettingsSection[] {
  const sections: SettingsSection[] = ["account", "preferences", "notifications", "servers"];
  if (access.workspace && access.guest) {
    sections.push("general", ...(access.canUseImports ? ["import" as const] : []), "connections");
  } else if (access.workspace) {
    // 요청 and 애널리틱스 are no member's.
    sections.push(
      "general", ...(access.touchList || !access.canManage ? [] : ["requests" as const]), "people",
      ...(access.canManage ? ["sidebar" as const] : []),
      // An analytics viewer sees the analytics of the workspaces they are in, and a billing admin the organization's
      // usage, as their roles say.
      ...(access.canManage || access.organizationParts?.analytics ? ["analytics" as const] : []),
      ...(access.canUseImports ? ["import" as const] : []),
      ...(access.canManage || access.organizationBilling ? ["usage" as const] : []),
      ...(access.restricted ? [] : ["integrations" as const]), "connections", "verified-pages", "public-pages",
      ...(access.touchList ? [] : ["emoji" as const]), ...(access.restricted ? [] : ["developer" as const]),
      ...(access.canManage ? ["teamspaces" as const] : []),
      // Each admin role shows only the settings it covers.
      ...(access.canViewEnterprise ? [
        ...(access.enterpriseItems.security ? ["sharing-security" as const] : []),
        ...(access.enterpriseItems.identity ? ["identity" as const] : []),
        "enterprise" as const,
      ] : []),
      ...(access.canReadOrganization ? ["organization" as const] : []),
    );
  } else if (!access.workspacePending) {
    // Their agents, and the outside services that are theirs, in no workspace (WorkspaceAIConnections, OwnConnectionsSection).
    sections.push("connections", "integrations");
  }
  // The server management page's line, for one who sees a part of the page;
  // its sections are the page's alone.
  if (serverAdminSections({ administrator: access.administrator }).length > 0) sections.push(SERVER_ADMIN_LINE);
  return sections;
}

const ACCOUNT_SECTIONS: readonly SettingsSection[] = ["account", "preferences", "notifications", "servers"];

/**
 * The section the window shows: the one asked for when the person may see
 * it, the one asked for while that is still being read — a workspace's while
 * the workspaces are, so an address opens at its section from the window's
 * first frame, never the account first —, or else the
 * workspace's general settings for a workspace's section, and the account
 * for the rest, the server's sections among them (the page's own).
 */
export function visibleSettingsSection(section: SettingsSection, access: SettingsAccess): SettingsSection {
  if (section === "requests" && access.touchList && access.canManage) return visibleSettingsSection("people", access);
  if (settingsGroups(access).some((group) => group.sections.includes(section))) return section;
  // What a notice to a guest opens, of theirs alone (OwnConnectionsSection).
  if (section === "integrations" && access.workspace && access.guest) return section;
  const workspaceSection = !ACCOUNT_SECTIONS.includes(section) && !isServerAdminSection(section);
  const pending = (access.workspacePending === true && workspaceSection)
    || (access.workspace && (
      (access.canViewEnterprise === null && (section === "sharing-security" || section === "identity" || section === "enterprise"))
      // An admin role shows 분석 and 사용량 too, which wait for it as 조직 does.
      || (access.canReadOrganization === null && !access.guest && (section === "organization" || section === "analytics" || section === "usage"))
    ));
  if (pending) return section;
  return access.workspace && workspaceSection ? "general" : "account";
}

const WORKSPACE_ADDRESS_SECTIONS: Record<string, SettingsSection> = {
  overview: "general", general: "general", mcp: "connections", agents: "connections", connections: "connections", integrations: "integrations", "verified-pages": "verified-pages", "public-pages": "public-pages", emoji: "emoji", developer: "developer",
  analytics: "analytics", organization: "organization", "policies-domains": "organization",
  enterprise: "enterprise", identity: "identity", "sharing-security": "sharing-security", members: "people", people: "people",
  teamspaces: "teamspaces", usage: "usage", import: "import", requests: "requests", sidebar: "sidebar",
  // The server management page's former list of every workspace: each organization's own now, in 조직's Workspaces.
  workspaces: "organization", "server-workspaces": "organization",
};
// The part of its section a former name opens at.
const ADDRESS_PARTS: Record<string, string> = { workspaces: "workspaces", "server-workspaces": "workspaces" };
const ACCOUNT_ADDRESS_SECTIONS: Record<string, SettingsSection> = {
  profile: "account", security: "account", account: "account", preferences: "preferences",
  notifications: "notifications", servers: "servers",
};

/** A name's section in one of the maps above, never a name every object has ("constructor"). */
function namedIn(names: Record<string, SettingsSection>, name: string): SettingsSection | undefined {
  return Object.hasOwn(names, name) ? names[name] : undefined;
}

/**
 * The section an address's name stands for: the window's own name for it, a
 * name the former consoles gave it, or a server section's (serverAdminSectionNamed)
 * — a workspace's or the account's first, so "general" is the workspace's.
 */
function addressSection(name: string): SettingsSection | undefined {
  return namedIn(WORKSPACE_ADDRESS_SECTIONS, name) ?? namedIn(ACCOUNT_ADDRESS_SECTIONS, name)
    ?? (SETTINGS_SECTIONS.has(name) ? name as SettingsSection : undefined) ?? serverAdminSectionNamed(name);
}

/**
 * The server management page's address an address of the settings stands
 * for, or null: /admin/settings — the former server console, whose own
 * address meant its mail settings — naming a server section or none, and a
 * settings address naming one (/settings/server-tunnel, /settings/backups,
 * ?section=apps …), the part, the app to review or the app's row kept. The
 * links the server makes for its notices and an agent's steps, and those in
 * guides, open the page so.
 */
export function legacyServerAdminAddress(path: string, search: string): string | null {
  // Under the pages' own /pages/ as at the root's address (pagesAddressSpace.mjs).
  const pathname = rootPagesPath(path);
  const params = new URLSearchParams(search);
  const requested = params.get("section") ?? "";
  let section: SettingsSection | undefined;
  if (pathname === "/admin/settings" || pathname === "/admin/settings/") {
    const named = serverAdminSectionNamed(requested);
    // One that names the workspace's or the account's opens the window.
    if (!named && addressSection(requested)) return null;
    section = named ?? "server-email";
  } else if (routeInfoFromPath(pathname).kind === "settings") {
    section = addressSection(/^\/settings\/([a-z-]+)\/?$/u.exec(pathname)?.[1] ?? requested);
    if (!section || !isServerAdminSection(section)) return null;
  } else return null;
  return serverAdminHref({ section, ...settingsPart(params), appInstall: params.get("install") ?? undefined, appRow: params.get("app") ?? undefined });
}

/**
 * The window an address of the former consoles opens, and the place it
 * goes back to: /settings (the workspace console) and /admin/settings keep
 * working as links. A section is named after
 * /settings/ or by ?section=, by any section's own name (notifications …) as
 * well as the consoles' names: an address a person or an agent writes from
 * the window's names opens the window, not "page not found". One the person
 * may not see opens where visibleSettingsSection says; one naming a server
 * section opens the server management page (legacyServerAdminAddress).
 */
export function legacySettingsAddress(path: string, search: string): {
  state: SettingsWindowState;
  returnTo: string;
} | null {
  const pathname = rootPagesPath(path);
  const params = new URLSearchParams(search);
  const requested = params.get("section") ?? "";
  if (legacyServerAdminAddress(pathname, search)) return null;
  if (pathname === "/admin/settings" || pathname === "/admin/settings/") {
    const other = addressSection(requested);
    return other ? { state: { section: other, ...namedPart(requested), ...settingsPart(params) }, returnTo: returnAddress(params.get("from")) } : null;
  }
  const route = routeInfoFromPath(pathname);
  if (route.kind === "settings") {
    const named = /^\/settings\/([a-z-]+)\/?$/u.exec(pathname)?.[1];
    const section = addressSection(named ?? requested) ?? "general";
    // The people's address shows the people; its form opens only when asked
    // for. The import's opens Notion's window when asked (`leafen setup notion`),
    // and at the token's step again on the way back from Notion's token page.
    const via = params.get("via");
    const importArrival = via === "agent" || via === "token" || via === "direct" ? { importArrival: via } : {};
    const importSource = section === "import" && params.get("source") === "notion" ? { importSource: "notion" as const, ...importArrival } : {};
    const tool = params.get("tool") ?? "";
    const importTool = section === "import" && /^[a-z0-9.-]+(?::[a-z0-9-]+)?$/u.test(tool) ? { importTool: tool } : {};
    const byLink = params.get("bring") ?? "";
    const importedByLink = section === "import" && /^[a-z0-9-]{1,64}$/iu.test(byLink) ? { importedByLink: byLink } : {};
    return { state: { section, invite: section === "people" && params.has("invite"), ...importSource, ...importTool, ...importedByLink, ...namedPart(named ?? requested), ...settingsPart(params) },
      returnTo: returnAddress(params.get("from")) };
  }
  // /account is the account's own page, every app's (components/account/AccountPage.tsx), not this window.
  return null;
}

function namedPart(name: string): Pick<SettingsWindowState, "part"> {
  return Object.hasOwn(ADDRESS_PARTS, name) ? { part: ADDRESS_PARTS[name] } : {};
}

function settingsPart(params: URLSearchParams): Pick<SettingsWindowState, "part"> {
  const part = params.get("part") ?? "";
  return /^[a-z-]{1,32}$/u.test(part) ? { part } : {};
}

// Where a settings address leaves the window open over: the place it names
// after "from", else the pages' start. The root is no such place: in a
// browser it is the service chooser, which has no page under a window
// (lib/pagesEntrance.ts).
function returnAddress(candidate: string | null): string {
  const place = placeHere(candidate);
  const kind = place && routeInfoFromPath(place.pathname).kind;
  if (!place || kind === "account" || kind === "settings") return PAGES_PATH;
  return `${place.pathname === "/" ? PAGES_PATH : place.pathname}${place.search}${place.hash}`;
}
