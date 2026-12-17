import { useEffect, useMemo, useState } from "react";
import { LeafenApiError, request } from "@/apiTransport";
import type { UsableApp, UsableAppBlock, UsableAppPropertyEditor } from "@/appPlatformWire.generated";
import { fetchFromPlatform, platformAnswers } from "@/lib/appPlatform";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { isServerUnreachable, retryWhenServerMayAnswer } from "@/lib/serverReach";
import { organizationOperations, type OrganizationPlatformAppList } from "@/organizationWire.generated";
import type { Session } from "@/types";
import type { PlacedAvailability } from "./AppUnavailable";
import { latestReads, usableAppFor, useUsableAppList } from "./useUsableApps";

/**
 * An app of the platform layer as the pages are told of it — the apps the
 * person may use that show something in pages, named in their language:
 * blocks to put in a page, a panel beside one, lines in the "/" menu and in
 * a page's or a row's "…" menu, and editors that draw and enter a database
 * property's cells, by the same keys a page plugin's manifest gives them.
 * Its places are drawn by the platform, framed in the page
 * (PlatformSeatFrame), and its lines run its actions where they were chosen
 * (platformAppAction.ts).
 */
export type PlatformPageApp = {
  id: string;
  slug: string;
  name: string;
  icon: string;
  version: string;
  /** Whether the person let the app do all it asks to as them; where not, its place says so and leads to its page. */
  allowed: boolean;
  blocks: { key: string; name: string; defaultHeight: number }[];
  sidePanel: boolean;
  slashItems: { key: string; name: string; keywords: string[]; action?: string; block?: string }[];
  menuActions: { key: string; name: string; on: ("row" | "page")[]; action: string }[];
  /** Editors of the property types they take, each in a box as tall as it says (up to 480). */
  propertyEditors: { key: string; name: string; types: string[]; height: number }[];
};

/** What an app's "/" item runs where it was chosen: a page plugin's action, or a platform app's. */
export type PagesAppAction = { usable: UsableApp; action: string } | { platform: PlatformPageApp; action: string };

/**
 * The apps a page offers and draws in its organization: the page plugins and
 * the platform's apps together. Where both have an app of the same id, the
 * platform's draws it — a block keeps its app's id and its block's key, so a
 * page made with the plugin goes on with the platform's app as it is. The
 * platform's apps the organization turned off in its pages (its owner's or
 * IT admin's call, under its settings' page plugins, OrganizationPlatformApps)
 * are apart (`off`): there only their names show. To one who can't read the
 * organization's choice they are all off, its choice unknown (`offUnread`).
 */
export type PagesApps = {
  /** The page plugins the person may use, in every organization, but for those the platform draws here. */
  plugins: UsableApp[];
  /** Every page plugin the person may use, for a block whose app the platform has without that block. */
  allPlugins: UsableApp[];
  platform: PlatformPageApp[];
  off: PlatformPageApp[];
  offUnread: boolean;
  loaded: boolean;
};

const FRESH_MS = 10_000;
const appIdPattern = /^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*){2,}$/u;
const slugPattern = /^[a-z0-9][a-z0-9-]{1,39}$/u;
const keyPattern = /^[a-z][a-zA-Z0-9_-]{0,47}$/u;
const actionPattern = /^[a-z][a-z0-9_]{0,39}$/u;
// The property types an app's editor may take: those whose value stays in
// the property's own type, so the cells are Leafen's own again without it.
const editorTypes = new Set(["rich_text", "number", "select", "status", "multi_select", "checkbox", "url", "email", "phone"]);
const EDITOR_HEIGHT = 240;
const EDITOR_HIGHEST = 480;

type Off = { all: boolean; ids: ReadonlySet<string> };
type PlatformRead = { apps: PlatformPageApp[]; off: Off };
const NOTHING_OFF: Off = { all: false, ids: new Set() };

let cachedApps: { token: string; at: number; reading: Promise<PlatformPageApp[]> } | null = null;
const cachedOff = new Map<string, { token: string; at: number; reading: Promise<Off> }>();
const cachedAvailability = new Map<string, { token: string; at: number; reading: Promise<PlacedAvailability | null> }>();
// The last read for the person, kept while the server doesn't answer.
const lastRead = new Map<string, PlatformRead>();
onAppsChanged(() => { cachedApps = null; cachedOff.clear(); cachedAvailability.clear(); });

function text(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function list(value: unknown): unknown[] {
  return Array.isArray(value) ? value : [];
}

/** An app as the platform answered it, only as far as it holds to the platform's own rules. */
function readApp(value: unknown): PlatformPageApp | null {
  const app = (value ?? {}) as Record<string, unknown>;
  const id = text(app.id), slug = text(app.slug);
  if (!appIdPattern.test(id) || !slugPattern.test(slug)) return null;
  const line = (each: unknown) => (each ?? {}) as Record<string, unknown>;
  return {
    id, slug, name: text(app.name) || slug, icon: text(app.icon).startsWith(`/a/${slug}/`) ? text(app.icon) : "",
    version: text(app.version), allowed: app.allowed === true, sidePanel: app.sidePanel === true,
    blocks: list(app.blocks).map(line).filter((block) => keyPattern.test(text(block.key)))
      .map((block) => ({ key: text(block.key), name: text(block.name) || text(block.key),
        defaultHeight: Math.min(2000, Math.max(48, Number(block.defaultHeight) || 320)) })),
    slashItems: list(app.slashItems).map(line).filter((item) => keyPattern.test(text(item.key))
      && (actionPattern.test(text(item.action)) || keyPattern.test(text(item.block))))
      .map((item) => ({ key: text(item.key), name: text(item.name) || text(item.key),
        keywords: list(item.keywords).map(text).filter(Boolean),
        ...(text(item.action) ? { action: text(item.action) } : { block: text(item.block) }) })),
    menuActions: list(app.menuActions).map(line).filter((action) => keyPattern.test(text(action.key)) && actionPattern.test(text(action.action)))
      .map((action) => ({ key: text(action.key), name: text(action.name) || text(action.key), action: text(action.action),
        on: list(action.on).filter((on): on is "row" | "page" => on === "row" || on === "page") })),
    propertyEditors: list(app.propertyEditors).map(line).filter((editor) => keyPattern.test(text(editor.key)))
      .map((editor) => ({ key: text(editor.key), name: text(editor.name) || text(editor.key),
        types: list(editor.types).map(text).filter((type) => editorTypes.has(type)),
        height: Math.min(EDITOR_HIGHEST, Math.max(48, Number(editor.height) || EDITOR_HEIGHT)) }))
      .filter((editor) => editor.types.length > 0),
  };
}

/** The platform's apps the person may use in pages, read once for every place that asks within a few seconds. */
function readPlatformPageApps(session: Session): Promise<PlatformPageApp[]> {
  const now = Date.now();
  if (cachedApps && cachedApps.token === session.token && now - cachedApps.at < FRESH_MS) return cachedApps.reading;
  const reading = fetchFromPlatform("/a/_platform/api/pages", {}, session).then(async (response) => {
    // One that didn't answer for now is read again; any other refusal lists none.
    if (response.status >= 500 || response.status === 429) throw new Error(`The apps couldn't be read (${response.status}).`);
    if (!response.ok) return [];
    const { apps } = (await response.json()) as { apps?: unknown };
    return list(apps).map(readApp).filter((app): app is PlatformPageApp => app !== null);
  });
  cachedApps = { token: session.token, at: now, reading };
  reading.catch(() => { if (cachedApps?.reading === reading) cachedApps = null; });
  return reading;
}

/**
 * The platform's apps the organization turned off in its pages. One its
 * people can't read is taken as all of them off: the organization's choice
 * holds where it can't be known.
 */
function readPlatformAppsOff(session: Session, organizationId: string): Promise<Off> {
  const now = Date.now();
  const kept = cachedOff.get(organizationId);
  if (kept && kept.token === session.token && now - kept.at < FRESH_MS) return kept.reading;
  const reading = request<OrganizationPlatformAppList>(
    organizationOperations.listPlatformApps.path.replace("{organizationId}", encodeURIComponent(organizationId)),
    { method: organizationOperations.listPlatformApps.method }, session,
  ).then((answer): Off => ({ all: false, ids: new Set(answer.off) }), (failure: unknown) => {
    if (failure instanceof LeafenApiError && !isServerUnreachable(failure)) return { all: true, ids: new Set<string>() };
    throw failure;
  });
  cachedOff.set(organizationId, { token: session.token, at: now, reading });
  reading.catch(() => { if (cachedOff.get(organizationId)?.reading === reading) cachedOff.delete(organizationId); });
  return reading;
}

/** A platform app as an organization's page plugins list it among the apps in its pages, to turn it off there. */
export type PlatformAppListing = Pick<PlatformPageApp, "id" | "slug" | "name" | "icon">;

/** An app as the organization's settings answered it, only as far as it holds to the platform's own rules. */
function readListing(value: unknown): PlatformAppListing | null {
  const app = (value ?? {}) as Record<string, unknown>;
  const id = text(app.id), slug = text(app.slug);
  if (!appIdPattern.test(id) || !slugPattern.test(slug)) return null;
  return { id, slug, name: text(app.name) || slug, icon: text(app.icon).startsWith(`/a/${slug}/`) ? text(app.icon) : "" };
}

/**
 * The platform's apps that go into pages, as an organization's page plugins
 * list them, and those it turned off in its pages: for its owner and IT
 * admins, who turn them off, every one, those they don't use too; for its
 * other admins, those they may use. None where the server's platform
 * doesn't answer.
 */
export async function readOrganizationPlatformApps(session: Session, organizationId: string):
  Promise<{ apps: PlatformAppListing[]; off: string[]; canManage: boolean }> {
  if (!await platformAnswers()) return { apps: [], off: [], canManage: false };
  const choice = await request<OrganizationPlatformAppList>(
    organizationOperations.listPlatformApps.path.replace("{organizationId}", encodeURIComponent(organizationId)),
    { method: organizationOperations.listPlatformApps.method }, session,
  );
  const apps = choice.apps ? choice.apps.map(readListing).filter((app): app is PlatformAppListing => app !== null)
    : await readPlatformPageApps(session);
  return { apps, off: choice.off, canManage: choice.canManage };
}

const availabilityStates = new Set<PlacedAvailability["state"]>(["usable", "notInstalled", "stopped", "revoked", "notGranted", "guest"]);

/**
 * Why a platform app placed in a page doesn't draw there for the person, as
 * the platform says it (/a/_platform/api/availability), in the form a page
 * plugin's reason takes and marked as the platform's: one the platform
 * doesn't have — or a server whose platform doesn't answer — is not
 * installed; null where it couldn't say. Read once for every place of the
 * app that asks within a few seconds, and again as apps change.
 */
export function readPlatformAvailability(session: Session, appId: string): Promise<PlacedAvailability | null> {
  const now = Date.now();
  const kept = cachedAvailability.get(appId);
  if (kept && kept.token === session.token && now - kept.at < FRESH_MS) return kept.reading;
  const reading = askPlatformAvailability(session, appId);
  cachedAvailability.set(appId, { token: session.token, at: now, reading });
  reading.then((answer) => { if (!answer && cachedAvailability.get(appId)?.reading === reading) cachedAvailability.delete(appId); },
    () => { if (cachedAvailability.get(appId)?.reading === reading) cachedAvailability.delete(appId); });
  return reading;
}

async function askPlatformAvailability(session: Session, appId: string): Promise<PlacedAvailability | null> {
  const none: PlacedAvailability = { state: "notInstalled", canManage: false, platform: true };
  if (!await platformAnswers()) return none;
  const response = await fetchFromPlatform(`/a/_platform/api/availability?app=${encodeURIComponent(appId)}`, {}, session);
  if (!response.ok) return null;
  const answer = ((await response.json()) ?? {}) as Record<string, unknown>;
  const state = text(answer.state) as PlacedAvailability["state"];
  if (!availabilityStates.has(state)) return null;
  const names = answer.name && typeof answer.name === "object" && !Array.isArray(answer.name)
    ? Object.fromEntries(Object.entries(answer.name).filter((entry): entry is [string, string] => typeof entry[1] === "string")) : {};
  const slug = text(answer.slug);
  return { ...none, state, canManage: answer.canManage === true,
    ...(Object.keys(names).length ? { name: names } : {}), ...(slugPattern.test(slug) ? { slug } : {}) };
}

/** What the pages of an organization (or outside any) are told of the platform's apps. */
async function readPlatformPages(session: Session, organizationId: string | undefined): Promise<PlatformRead> {
  if (!await platformAnswers()) return { apps: [], off: NOTHING_OFF };
  const [apps, off] = await Promise.all([readPlatformPageApps(session),
    organizationId ? readPlatformAppsOff(session, organizationId) : Promise.resolve(NOTHING_OFF)]);
  return { apps, off };
}

/**
 * The apps a page offers and draws, as its organization uses them (PagesApps),
 * read again as apps change, as the person comes back to the window, and once
 * the server answers again. A server whose platform doesn't answer — one
 * built without it, or with it off — has none of its apps, and isn't asked.
 */
export function usePagesApps(session: Session | null | undefined, organizationId: string | undefined, enabled = true): PagesApps {
  const plugins = useUsableAppList(session, enabled);
  const [platform, setPlatform] = useState<PlatformRead & { loaded: boolean }>({ apps: [], off: NOTHING_OFF, loaded: false });
  useEffect(() => {
    if (!session || !enabled) return undefined;
    let live = true;
    let stopRetrying: (() => void) | null = null;
    const turns = latestReads();
    const keptKey = `${session.user.id}/${organizationId ?? ""}`;
    const read = () => {
      const latest = turns();
      readPlatformPages(session, organizationId).then((answer) => {
        if (!live || !latest()) return;
        stopRetrying?.();
        stopRetrying = null;
        lastRead.set(keptKey, answer);
        setPlatform({ ...answer, loaded: true });
      }, (failure: unknown) => {
        if (!live || !latest()) return;
        // Offline, the apps read last stay; none read yet, the organization's choice is unknown and holds.
        setPlatform({ ...(lastRead.get(keptKey) ?? { apps: [], off: { all: true, ids: new Set<string>() } }), loaded: true });
        if (isServerUnreachable(failure) && !stopRetrying) stopRetrying = retryWhenServerMayAnswer(read);
      });
    };
    read();
    const again = () => { if (document.visibilityState === "visible") read(); };
    const stopListening = onAppsChanged(read);
    document.addEventListener("visibilitychange", again);
    window.addEventListener("focus", again);
    return () => {
      live = false; stopRetrying?.(); stopListening();
      document.removeEventListener("visibilitychange", again); window.removeEventListener("focus", again);
    };
  }, [enabled, organizationId, session]);
  return useMemo(() => {
    const turnedOff = (app: PlatformPageApp) => Boolean(organizationId) && (platform.off.all || platform.off.ids.has(app.id));
    const usable = platform.apps.filter((app) => !turnedOff(app));
    const drawn = new Set(usable.map((app) => app.id));
    return {
      plugins: plugins.apps.filter((app) => !drawn.has(app.appId)), allPlugins: plugins.apps,
      platform: usable, off: platform.apps.filter(turnedOff), offUnread: platform.off.all, loaded: plugins.loaded && platform.loaded,
    };
  }, [organizationId, platform, plugins.apps, plugins.loaded]);
}

/** Who draws a block of an app here: the platform's app where it gives that block, else the page plugin that does. */
export function pagesBlockDrawer(pages: PagesApps, appId: string, blockKey: string, organizationId: string | undefined):
  { platform: PlatformPageApp; block: PlatformPageApp["blocks"][number] } | { plugin: UsableApp; block: UsableAppBlock | undefined } | null {
  const platform = pages.platform.find((app) => app.id === appId);
  const block = platform?.blocks.find((candidate) => candidate.key === blockKey);
  if (platform && block) return { platform, block };
  const plugin = usableAppFor(pages.allPlugins, appId, organizationId);
  return plugin ? { plugin, block: plugin.blocks?.find((candidate) => candidate.key === blockKey) } : null;
}

/**
 * Who draws the cells of a property that names an app's editor: the
 * platform's app where it gives that editor for the property's type, else
 * the page plugin that does; null where neither does here, and the cells are
 * Leafen's own.
 */
export function pagesPropertyEditorDrawer(pages: PagesApps, appId: string, editorKey: string, type: string, organizationId: string | undefined):
  { platform: PlatformPageApp; editor: PlatformPageApp["propertyEditors"][number] } | { plugin: UsableApp; editor: UsableAppPropertyEditor } | null {
  const platform = pages.platform.find((app) => app.id === appId);
  const given = platform?.propertyEditors.find((editor) => editor.key === editorKey && editor.types.includes(type));
  if (platform && given) return { platform, editor: given };
  const plugin = usableAppFor(pages.allPlugins, appId, organizationId);
  const editor = plugin?.propertyEditors?.find((candidate) => candidate.key === editorKey && candidate.types.includes(type));
  return plugin && editor ? { plugin, editor } : null;
}
