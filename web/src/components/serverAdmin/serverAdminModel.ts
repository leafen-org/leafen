import type { ManageAppsPlace } from "@/components/manageApps/ManageApps";
import { pushRoute, replaceRoute, routeInfoFromPath } from "@/lib/router";
import { placeHere } from "../../../../shared-web/src/placeHere";

// The server management page: the server's own administration — its
// accounts and their sign-in, mail, outside address, backups, updates and
// the rest — on one page of its own at /server, apart from every app's
// settings. It is the server's, not the pages': sign-in and an account's
// life (suspended, restored, deleted) are one per server for every app, so
// they are managed here once. Each service on the server and each app
// installed has one line in its apps ("앱 관리"), the same shape for each;
// what is inside a service —
// its workspaces, their pages and files, which apps an organization uses —
// is that service's own administrators', in its own settings. This file
// holds its address, its sections and who sees which of them; the server's
// own routes check the same again (internal/app/route_classes_administrator.go).

/** The page's address; a section's is /server/<its name>. */
export const SERVER_ADMIN_PATH = "/server";

/** The page's sections, in its list's order. */
export const SERVER_ADMIN_SECTIONS = [
  "server-general", "server-apps", "server-users", "server-sso", "server-managed", "server-audit", "server-email",
  "server-providers", "server-tunnel", "server-map", "server-updates", "server-data", "server-standby", "server-restore",
] as const;
export type ServerAdminSection = typeof SERVER_ADMIN_SECTIONS[number];

/** The settings window's one line that leads here, for those who see the page. */
export const SERVER_ADMIN_LINE = "server-admin";

/** What decides the sections a person sees. */
export type ServerAdminAccess = {
  /** The person administers the server. */
  administrator: boolean;
  /** The server has the organization module, whose managed users the page manages. */
  managedUsers?: boolean;
  /** The server has the organization module, whose single sign-on section the page holds. */
  ssoConnections?: boolean;
  /** The person administers an SSO connection, not the server: its section and its managed people are theirs. */
  ssoAdministrator?: boolean;
};

/**
 * The page's permission boundary on the screen: the sections this person
 * sees, none for one who sees no part of the page — its line in the settings
 * window, the service chooser's row and the page itself stay away from them.
 */
export function serverAdminSections(access: ServerAdminAccess): ServerAdminSection[] {
  if (!access.administrator) {
    if (!access.ssoAdministrator || !access.ssoConnections) return [];
    return SERVER_ADMIN_SECTIONS.filter((section) => section === "server-sso" || (section === "server-managed" && access.managedUsers === true));
  }
  return SERVER_ADMIN_SECTIONS.filter((section) => (section !== "server-managed" || access.managedUsers === true)
    && (section !== "server-sso" || access.ssoConnections === true));
}

// A section's item, as the page names it in English, where that isn't the
// part of its own name after "server-": what a person reading it writes in
// an address (2026-12-01: "?section=backups" opened 일반).
const SERVER_ITEM_NAMES: Record<string, ServerAdminSection> = {
  backups: "server-data", "email-delivery": "server-email", "sign-up-and-login": "server-providers",
  "access-from-outside": "server-tunnel", "audit-log": "server-audit", "standby-server": "server-standby",
  "restore-and-move": "server-restore", "app-catalog": "server-apps",
  // The page's former section of the server's services, now among its apps ("앱 관리").
  services: "server-apps", "server-services": "server-apps",
};

/**
 * The page's former section of every workspace on the server, whose list is
 * now each organization's, in its settings (organization › Workspaces): an
 * address naming it — /server/workspaces, ?section=workspaces — opens there
 * for one who administers their organization (ServerAdminPage).
 */
export const SERVER_WORKSPACES_MOVED = "workspaces";

/** Whether an address's name is the page's former workspaces section. */
export function namesMovedServerWorkspaces(name: string): boolean {
  return name === SERVER_WORKSPACES_MOVED || name === `server-${SERVER_WORKSPACES_MOVED}`;
}

/**
 * The section a name stands for: its own name (server-data), the part after
 * "server-" as the product's notices and guides write it (apps, tunnel,
 * users, providers …), or its item's name (backups).
 */
export function serverAdminSectionNamed(name: string): ServerAdminSection | undefined {
  return SERVER_ADMIN_SECTIONS.find((section) => section === name || section === `server-${name}`)
    ?? (Object.hasOwn(SERVER_ITEM_NAMES, name) ? SERVER_ITEM_NAMES[name] : undefined);
}

/** Whether a settings section is one of this page's, or the window's line leading here. */
export function isServerAdminSection(section: string): section is ServerAdminSection | typeof SERVER_ADMIN_LINE {
  return section === SERVER_ADMIN_LINE || (SERVER_ADMIN_SECTIONS as readonly string[]).includes(section);
}

/** The data section's part that holds the moves stuck going back, which their notice opens at (internal/app/undo_holds.go). */
export const HELD_MOVES_PART = "held-undos";

/** Where the page opens: a section, at a part of it, a catalog app's review or an installed app's details in its apps. */
export type ServerAdminPlace = {
  section: string;
  part?: string;
  appInstall?: string;
  appRow?: string;
  /** The account whose profile the managed users open at, or that the users' list opens on alone. */
  account?: string;
  /** The move its notice said is stuck going back, which the data section says when it no longer is; "" where the address names none. */
  heldMove?: string;
  /** What someone here imported and Leafen withdrew since, whose window its notice opens over the apps, by the import's ID. */
  revokedImport?: string;
  /** Rows lit as it opens, by title, as the settings search's found row is. */
  lit?: string[];
};

/**
 * Where "앱 관리" opens for a place of the page: the tab its part names —
 * "installed", "browse" (the app market), "updates" —, the market of the page
 * plugins ("plugins", as a page plugin's "not installed" notice opens it), an
 * installed app's details or a catalog's plugin to review.
 */
export function manageAppsPlaceOf(place: ServerAdminPlace): ManageAppsPlace {
  const tab = place.part === "browse" || place.part === "updates" ? place.part : "installed";
  return { tab, ...(place.part === "plugins" ? { plugins: true } : {}), ...(place.appRow ? { app: place.appRow } : {}),
    ...(place.appInstall ? { install: place.appInstall } : {}) };
}

// The sections an address opens at one account.
const namesAccount = (section: string) => section === "server-managed" || section === "server-users";

/** The page's address for a place on it; its general section is the page's own address. */
export function serverAdminHref(place: ServerAdminPlace): string {
  const section = place.section === SERVER_ADMIN_LINE ? "server-general" : place.section;
  const name = section.slice("server-".length);
  const path = section === "server-general" ? SERVER_ADMIN_PATH : `${SERVER_ADMIN_PATH}/${name}`;
  const query = new URLSearchParams();
  if (place.part) query.set("part", place.part);
  if (section === "server-apps" && place.appInstall) query.set("install", place.appInstall);
  else if (section === "server-apps" && place.appRow) query.set("app", place.appRow);
  if (namesAccount(section) && place.account) query.set("account", place.account);
  return query.size ? `${path}?${query}` : path;
}

/**
 * The page's address for a settings place asking for one of its sections —
 * the settings window's line, a notice's "백업 켜기", an app's "앱 열기" —,
 * or null for any other: one boundary for every way into the server's
 * sections, which the settings window no longer holds.
 */
export function serverAdminAddress(place: ServerAdminPlace): string | null {
  return isServerAdminSection(place.section) ? serverAdminHref(place) : null;
}

// Rows the settings search found for a section of the page, lit as it opens
// there (the address carries the section, not what was found).
let arrivingLit: { section: string; lit: string[] } | null = null;

// Where the page was come to from — a page, an app, the settings over
// them — which its "리펜으로 돌아가기" goes back to; the services' start
// otherwise.
let cameFrom: string | null = null;

/** Notes the place here the page is come to from: an address on this server, never one of the page's own. */
export function noteServerAdminCameFrom(path: string | null | undefined) {
  const place = placeHere(path);
  if (!place || routeInfoFromPath(place.pathname).kind === "server") return;
  cameFrom = `${place.pathname}${place.search}${place.hash}`;
}

/** Where the page's way back goes: the place it was come to from, else the services' start. */
export function serverAdminWayBack(): string {
  return cameFrom ?? "/";
}

/** Goes to the page at a place; `replace` takes the current address's place in the history. */
export function openServerAdmin(place: ServerAdminPlace, replace = false) {
  // The apps' rows the search finds — their rules — are Installed's.
  const address = serverAdminAddress(place.section === "server-apps" && place.lit?.length && !place.part ? { ...place, part: "installed" } : place);
  if (!address) return;
  const section = place.section === SERVER_ADMIN_LINE ? "server-general" : place.section;
  arrivingLit = place.lit?.length ? { section, lit: place.lit } : null;
  if (typeof window !== "undefined") noteServerAdminCameFrom(`${window.location.pathname}${window.location.search}${window.location.hash}`);
  if (replace) replaceRoute(address);
  else pushRoute(address);
}

/** The rows to light as the page opens at `section`, once. */
export function takeArrivingLit(section: string): string[] | undefined {
  const arriving = arrivingLit;
  arrivingLit = null;
  return arriving?.section === section ? arriving.lit : undefined;
}

/** The section and its place an address of the page names; an unknown name opens the page's general section. */
export function serverAdminPlaceAt(pathname: string, search: string): ServerAdminPlace & { section: ServerAdminSection; moved?: "workspaces" } {
  const name = /^\/server\/([a-z][a-z-]{0,39})\/?$/u.exec(pathname)?.[1];
  const section = (name && serverAdminSectionNamed(name)) || "server-general";
  if (name && namesMovedServerWorkspaces(name)) return { section, moved: "workspaces" };
  const params = new URLSearchParams(search);
  const part = params.get("part") ?? "";
  return {
    section,
    ...(/^[a-z-]{1,32}$/u.test(part) ? { part } : {}),
    ...(section === "server-apps" && params.get("install") ? { appInstall: params.get("install") ?? undefined } : {}),
    ...(section === "server-apps" && !params.get("install") && params.get("app") ? { appRow: params.get("app") ?? undefined } : {}),
    ...(namesAccount(section) && params.get("account") ? { account: params.get("account") ?? undefined } : {}),
    ...(section === "server-apps" && /^[a-z0-9-]{1,64}$/iu.test(params.get("revoked") ?? "") ? { revokedImport: params.get("revoked") ?? undefined } : {}),
    ...(section === "server-data" && part === HELD_MOVES_PART ? { heldMove: params.get("move") ?? "" } : {}),
  };
}
