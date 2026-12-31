import type { AppCatalogBrowse, AppCatalogEntry, UsableApp } from "@/appPlatformWire.generated";
import { appMaker, appText, type AppMaker } from "@/components/admin/administratorAppsApi";
import type { InstalledServiceApp } from "@/components/serviceChooser/installedServiceApps";
import { type MarketInstalled, unlistedInstalled } from "./appMarketInstalled";
import { entryLanguages, leafensOwn } from "./appMarketLanguages";

/** A device an app says it is made for, as its listing names it. */
export type MarketDevice = "desktop" | "mobile";

/**
 * What an app's one round button does for the server's administrator:
 * installs, updates or opens it — or, with nothing to press, says why: it is
 * installed with no page of its own to open, or needs a newer Leafen.
 */
export type MarketAction = "install" | "update" | "downgrade" | "open" | "installed" | "needsLeafen";

/** An app as the market draws it, from the trusted catalogs' list or the installed apps no catalog lists. */
export type MarketApp = {
  /** Its catalog, none for an installed app no catalog lists, and its id, "/" between. */
  key: string;
  catalogId: string;
  catalogName: string;
  builtin: boolean;
  id: string;
  name: string;
  summary: string;
  /** Who made it, in the reader's words ("리펜 제공" or "<developer> 제작"). */
  maker: AppMaker;
  iconUrl?: string;
  category: string;
  /** Known from the administrator's list: an app on the app platform or a page plugin. */
  kind?: AppCatalogEntry["kind"];
  version?: string;
  installedVersion?: string;
  minLeafen?: string;
  reviewed: boolean;
  network: string;
  updated?: string;
  /** The devices its listing says it is made for; none said is every device. */
  devices?: MarketDevice[];
  /** The languages it speaks (entryLanguages), which decide the lists it is in (appMarketLanguages.ts). */
  languages: readonly string[];
  /** Leafen's own, named in every language Leafen's screens speak. */
  leafens: boolean;
  /** Installed here, at any version. */
  installed: boolean;
  action: MarketAction;
  /** Where "열기" goes. */
  openPath?: string;
  /** Its catalog's entry, which installs and reviews it, or what the installed app says of itself. */
  entry: AppCatalogEntry;
  /**
   * Made here: an app on the app platform no catalog lists that was installed
   * from its package's file — one built for this server, as an agent's is —,
   * which its page offers to publish for other Leafen servers (AppPublishGuide).
   */
  madeHere: boolean;
};

/** The market's two shelves, always shown under its head: apps, and games (the catalogs' category "games"). */
export type MarketShelf = "apps" | "games";

/**
 * Which of the one list's two kinds a market shows: the apps on the app
 * platform — "앱 추가", on the start screen and in Server admin › Apps — or
 * the page plugins, which an organization's settings browse (their
 * "플러그인 추가"). The kind is the app's package's to say; the server fills
 * in a page plugin's where an older entry names none.
 */
export type MarketKind = AppCatalogEntry["kind"];

/** Whether an app is of the market's kind. */
export function ofKind(app: MarketApp, kind: MarketKind) {
  return (app.kind ?? "page-plugin") === kind;
}

/** How the list is narrowed and ordered, behind the market's one filter button. */
export type MarketFilters = {
  category: string;
  noNetwork: boolean;
  /** By name, as the market opens, or the latest updated first. */
  sort: "name" | "updated";
  /** The catalogs left out, by id. */
  hiddenCatalogs: string[];
};

export const MARKET_FILTERS: MarketFilters = { category: "", noNetwork: false, sort: "name", hiddenCatalogs: [] };

/** Whether the filters differ from how the market opens. */
export function filtersChanged(filters: MarketFilters) {
  return filters.category !== "" || filters.noNetwork || filters.sort !== "name" || filters.hiddenCatalogs.length > 0;
}

// The devices a listing says the app is made for; a listing that names none
// (an older entry, a built-in app) is shown for every device.
function listedDevices(entry: AppCatalogEntry): MarketDevice[] | undefined {
  const named = (entry.devices ?? []).filter((device): device is MarketDevice => device === "desktop" || device === "mobile");
  return named.length ? named : undefined;
}

/** The device the market opens on: the one in use — a phone's screen is mobile, any other the desktop's. */
export function deviceInUse(phone: boolean): MarketDevice {
  return phone ? "mobile" : "desktop";
}

/** Whether an app is made for the desktop alone, which a phone's list marks. */
export function desktopOnly(app: MarketApp) {
  return Boolean(app.devices && !app.devices.includes("mobile"));
}

const keyOf = (catalogId: string, id: string) => `${catalogId}/${id}`;

// An app the platform installed opens at its own address, as the start screen's card for it does.
function cardFor(cards: readonly InstalledServiceApp[], id: string, slug?: string) {
  return cards.find((card) => (card.id && card.id === id) || (slug && card.slug === slug));
}

// The administrator's button, as the server reckons the versions: an earlier
// version than the one installed is no update, and one this server is too
// old for says the Leafen it needs — unless the app is installed at another
// version, which runs on.
function administratorAction(entry: AppCatalogEntry, openPath: string | undefined): MarketAction {
  const installed = Boolean(entry.installedVersion)
    && (entry.installedChange === "reinstall" || entry.installedVersion === entry.version || !entry.fits);
  if (installed) return openPath ? "open" : "installed";
  if (!entry.fits) return "needsLeafen";
  if (!entry.installedVersion) return "install";
  return entry.installedChange === "downgrade" ? "downgrade" : "update";
}

// Whether an entry is an app installed here from its package's file that no catalog lists, by where its installed version came from.
function madeHere(entry: AppCatalogEntry, installed: MarketInstalled | null) {
  return entry.kind === "service-app" && entry.catalogId === "" && installed?.kind === "service-app"
    && installed.apps.some((app) => app.slug === entry.slug && app.source?.kind === "file");
}

// Where a page plugin the administrator may use opens: its own page, if it has one.
function pluginPath(usable: readonly UsableApp[], appId: string) {
  const own = usable.find((app) => app.appId === appId);
  return own?.fullPage ? `/apps/${own.slug}` : undefined;
}

/**
 * The market's apps, for the server's administrator: the trusted catalogs'
 * list with what installing does, the installed apps none of them lists
 * (unlistedInstalled), and where an installed app opens — an app on the app
 * platform at its own address, as the start screen's card for it does, a
 * page plugin at its page, and which of them were made here (`madeHere`).
 * A version a catalog revoked isn't offered.
 */
export function marketApps({ browse, installed, cards, usable, language }: {
  browse: AppCatalogBrowse;
  /** The apps installed here, null while they couldn't be read. */
  installed: MarketInstalled | null;
  cards: readonly InstalledServiceApp[];
  usable: readonly UsableApp[];
  language: string;
}): MarketApp[] {
  const entries = installed ? [...browse.apps, ...unlistedInstalled(installed, browse.apps)] : browse.apps;
  return entries.filter((entry) => !entry.revoked).map((entry) => {
    const openPath = entry.kind === "service-app" ? cardFor(cards, entry.id, entry.slug)?.path : pluginPath(usable, entry.id);
    return {
      key: keyOf(entry.catalogId, entry.id), catalogId: entry.catalogId, catalogName: entry.catalogName, builtin: entry.catalogKind === "builtin", id: entry.id,
      name: appText(entry.name, language), summary: appText(entry.summary, language),
      maker: appMaker(entry.developer, { builtin: entry.catalogKind === "builtin", claimed: entry.developerClaimed }, language),
      iconUrl: entry.iconUrl, category: entry.category, kind: entry.kind, version: entry.version, installedVersion: entry.installedVersion || undefined,
      minLeafen: entry.minLeafen, reviewed: entry.reviewed, network: entry.network, updated: entry.updated, devices: listedDevices(entry),
      languages: entryLanguages(entry), leafens: leafensOwn(entry), installed: Boolean(entry.installedVersion),
      action: administratorAction(entry, openPath), openPath, entry, madeHere: madeHere(entry, installed),
    };
  });
}

/** The catalogs the list's apps come from, each once, for the filter's "목록". */
export function marketCatalogs(apps: readonly MarketApp[]) {
  const seen = new Map<string, { id: string; name: string; builtin: boolean }>();
  for (const app of apps) {
    if (app.catalogId && !seen.has(app.catalogId)) seen.set(app.catalogId, { id: app.catalogId, name: app.catalogName, builtin: app.builtin });
  }
  return [...seen.values()];
}

/** Whether the list knows when its apps were last updated (a built-in app's entry doesn't say). */
export function knowsUpdates(apps: readonly MarketApp[]) {
  return apps.some((app) => Boolean(app.updated));
}

/** The list in the filter's order: by name, or the latest updated first. */
export function ordered(apps: readonly MarketApp[], sort: MarketFilters["sort"]) {
  return [...apps].sort(sort === "updated"
    ? (left, right) => (right.updated ?? "").localeCompare(left.updated ?? "") || left.name.localeCompare(right.name)
    : (left, right) => left.name.localeCompare(right.name));
}

/** Whether an app stands on a shelf: games on theirs, every other app on the apps'. */
export function onShelf(app: MarketApp, shelf: MarketShelf) {
  return (app.category === "games") === (shelf === "games");
}

/**
 * Where the list stands: the apps on a shelf made for a device — one whose
 * listing names no device for each —, or, with no shelf, every page plugin.
 */
export type MarketPlace = { kind: "service-app"; shelf: MarketShelf; device: MarketDevice } | { kind: "page-plugin" };

/** Whether an app stands where the list does (MarketPlace). */
export function inPlace(app: MarketApp, place: MarketPlace) {
  if (!ofKind(app, place.kind)) return false;
  return place.kind === "page-plugin" || (onShelf(app, place.shelf) && (!app.devices || app.devices.includes(place.device)));
}

/**
 * The apps where the list stands that the search and the filters leave. A
 * search reads an app's tags too, which hold what people call a thing by
 * where its words have another name for it ("옵시디언" for Obsidian).
 */
export function filtered(apps: readonly MarketApp[], place: MarketPlace, filters: MarketFilters, query: string) {
  const words = query.trim().toLowerCase();
  return apps.filter((app) => inPlace(app, place)
    && (!filters.category || app.category === filters.category)
    && (!filters.noNetwork || app.network === "none")
    && !filters.hiddenCatalogs.includes(app.catalogId)
    && (!words || [app.name, app.summary, app.maker.builtin ? "" : app.maker.developer, app.catalogName, ...app.entry.tags].join(" ").toLowerCase().includes(words)));
}
