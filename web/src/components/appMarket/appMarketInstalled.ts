import type { AppCatalogEntry, AppInstall } from "@/appPlatformWire.generated";
import { listInstalledApps } from "@/components/admin/administratorAppsApi";
import { readServerPlatformApps, type PlatformApp } from "@/components/admin/platformAppsApi";
import type { Session } from "@/types";

// What is installed here that no trusted catalog lists: an app installed
// from its package's file or a GitHub release, or one whose catalog is no
// longer trusted or lists it no more. The market has them beside the
// catalogs' — installed, with their way in — so that a search for one finds
// it rather than offering to have it made.

/** The installed apps of the market's kind, as Server admin › Apps lists them. */
export type MarketInstalled = { kind: "service-app"; apps: readonly PlatformApp[] } | { kind: "page-plugin"; apps: readonly AppInstall[] };

/** The installed apps of one kind, read for the server's administrator. */
export async function readMarketInstalled(session: Session, kind: AppCatalogEntry["kind"]): Promise<MarketInstalled> {
  return kind === "service-app" ? { kind, apps: (await readServerPlatformApps(session))?.apps ?? [] } : { kind, apps: (await listInstalledApps(session)).installs };
}

// What an installed version says of itself, at its own version, and no catalog: nothing to install or to update it from.
function installedEntry(app: Pick<AppCatalogEntry, "kind" | "id" | "slug" | "name" | "version" | "developer"> & Partial<AppCatalogEntry>): AppCatalogEntry {
  return {
    catalogId: "", catalogName: "", catalogKind: "partner", summary: {}, category: "", tags: [], reviewed: false, score: 0, downloads: 0, added: "", updated: "",
    languages: [], paid: false, network: "none", risk: "medium", featured: false, example: false, installedVersion: app.version, installedChange: "reinstall",
    revoked: false, minLeafen: "", fits: true, keyFingerprint: "", uses: [], agent: false, schedules: 0, devices: [], screenshots: { mobile: [], desktop: [] },
    license: "", changes: {}, repo: "", ...app,
  };
}

// How a page plugin reaches outside the server, by the lines its administrator approved.
function pluginNetwork(install: AppInstall): AppCatalogEntry["network"] {
  const kinds = new Set(install.permissions.map((permission) => permission.kind));
  if (kinds.has("directAddress")) return "direct";
  return ["relayAddress", "privateNetwork", "socket", "settingSocket", "outsideSignIn"].some((kind) => kinds.has(kind)) ? "relay" : "none";
}

/**
 * The installed apps none of `listed` is, as entries of no catalog. One
 * revoked isn't offered, as a catalog's revoked version isn't, and one in
 * the trash isn't installed.
 */
export function unlistedInstalled(installed: MarketInstalled, listed: readonly AppCatalogEntry[]): AppCatalogEntry[] {
  if (installed.kind === "page-plugin") {
    const known = new Set(listed.filter((entry) => entry.kind === "page-plugin").map((entry) => entry.id));
    return installed.apps.filter((app) => !known.has(app.appId) && !app.removedAt && app.status !== "revoked").map((app) => installedEntry({
      kind: "page-plugin", id: app.appId, slug: app.slug, name: app.name, languages: app.languages ?? [], summary: app.description, version: app.version, iconUrl: app.iconUrl,
      developer: app.developer.name, developerClaimed: app.developer.claimed, catalogKind: app.trust === "builtin" ? "builtin" : "partner", network: pluginNetwork(app),
    }));
  }
  // The platform names an app by its slug, one app's alone on a server; the catalogs' lists mark theirs as installed by its own id.
  const known = new Set(listed.filter((entry) => entry.kind === "service-app" && entry.installedVersion).map((entry) => entry.slug));
  return installed.apps.filter((app) => !known.has(app.slug) && !app.revoked).map((app) => installedEntry({
    kind: "service-app", id: app.id, slug: app.slug, name: { en: app.name }, languages: app.languages ?? [], version: app.version, iconUrl: app.icon,
    developer: app.developer ?? "", developerClaimed: app.developerClaimed,
    reviewed: app.source?.reviewed === true, keyFingerprint: app.signedBy ?? "", agent: Boolean(app.agent), schedules: app.schedules?.length ?? 0,
    license: app.license ?? "",
    uses: app.uses.map((use) => ({ service: use.service, may: use.may, why: use.why ? { en: use.why } : {} as Record<string, string> })),
  }));
}
