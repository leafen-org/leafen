import { NO_ARRANGEMENT, type Arrangement } from "@/components/startScreen/startArrangement";
import type { StartScreenFeatured } from "@/components/startScreen/startScreenApi";
import { forgetEveryFirst, keepFirst, keptFirst } from "../../../shared-web/src/keptFirst";
import { loadSession } from "./authSessionStore";

// What the start screen's first picture is drawn with (shared-web
// keptFirst.ts): the account's own places and lines on it as the server last
// said them, so a person coming back to it finds each where it was rather
// than the lines under the apps moved down as these come. The screen asks for
// all of it as before, and what it is told is drawn and kept in its place:
// this says where things stand, never what the person may do — an app taken
// away or an administrator's page opened from here is refused by the server.

/** An app the platform installed, as the start screen's card shows it. */
/** An installed app as the start screen has it; `manages`, the person was given it to manage. */
export type KeptApp = { id?: string; slug: string; name: string; path: string; icon: string; manages?: boolean };

export type StartScreen = {
  /** Whether the server's platform answers, and the installed apps the person may open. */
  apps: { platform: boolean; apps: KeptApp[] };
  /** The person's own order of the screen's places and those they hid, and for its administrator the app it offers. */
  arrangement: Arrangement;
  /** For its administrator, the installed apps a newer version waits for, by their slugs. */
  updates: string[];
  /** Whether they administer the server, and whether a newer version of it waits. */
  administrator: boolean;
  updateWaits: boolean;
  /** How many agents are connected for them, and whether they have a workspace to connect one to. */
  agents: number;
  hasWorkspace: boolean;
};

const isText = (value: unknown): value is string => typeof value === "string";
const isApp = (value: unknown): value is KeptApp => {
  const app = value as KeptApp | null;
  return isText(app?.slug) && isText(app.name) && isText(app.path) && /^\/a\/[a-z0-9-]{2,40}\/$/u.test(app.path) && isText(app.icon) && app.icon.startsWith(app.path);
};

const isIds = (value: unknown): value is string[] => Array.isArray(value) && value.every(isText);

/** The app offered the administrator as the server said it: its icon a picture's data address, or none. */
const isFeatured = (value: unknown): value is StartScreenFeatured => {
  const featured = value as StartScreenFeatured | null;
  return isText(featured?.app) && isText(featured.catalog) && isText(featured.version) && isText(featured.iconUrl)
    && (!featured.iconUrl || featured.iconUrl.startsWith("data:image/")) && typeof featured.name === "object" && featured.name !== null
    && Object.values(featured.name).every(isText);
};

/** What was kept of the account's start screen, each part only as it would have been written. */
export function keptStartScreen(userId: string): Partial<StartScreen> {
  let kept: Partial<StartScreen> | null = null;
  try {
    kept = JSON.parse(keptFirst("startScreen", userId) ?? "null") as Partial<StartScreen> | null;
  } catch {
    kept = null;
  }
  if (typeof kept !== "object" || kept === null) return {};
  const { apps, arrangement, updates, administrator, updateWaits, agents, hasWorkspace } = kept;
  return {
    ...(apps && Array.isArray(apps.apps) && apps.apps.every(isApp) ? { apps: { platform: apps.platform === true, apps: apps.apps } } : {}),
    // Without the unread counts, which are only as good as when they were read.
    ...(isIds(arrangement?.order) && isIds(arrangement?.hidden) ? { arrangement: {
      ...NO_ARRANGEMENT, order: arrangement.order, hidden: arrangement.hidden,
      ...(administrator === true && isFeatured(arrangement.featured) ? { featured: arrangement.featured } : {}),
    } } : {}),
    ...(administrator === true && isIds(updates) ? { updates } : {}),
    ...(typeof administrator === "boolean" ? { administrator, updateWaits: administrator && updateWaits === true } : {}),
    ...(typeof agents === "number" && agents >= 0 ? { agents } : {}),
    ...(typeof hasWorkspace === "boolean" ? { hasWorkspace } : {}),
  };
}

/** Keeps a part of the account's start screen as the server said it: nothing of an account signed out while it was asked. */
export function keepStartScreen(userId: string, said: Partial<StartScreen>): void {
  if (loadSession()?.user.id !== userId) return;
  const next = { ...keptStartScreen(userId), ...said };
  keepFirst("startScreen", userId, JSON.stringify(next));
}

/**
 * The server's apps changed, or who may use them: no one's start screen here
 * is drawn with the ones it had, removed ones among them, nor the app it
 * offered, maybe installed now, till it has read them again.
 */
export function forgetKeptApps(): void {
  forgetEveryFirst("startScreen", (said) => {
    try {
      const kept = (JSON.parse(said) ?? {}) as Partial<StartScreen>;
      const arrangement = kept.arrangement ? { ...kept.arrangement, featured: undefined } : undefined;
      return JSON.stringify({ ...kept, arrangement, apps: undefined, updates: undefined });
    } catch {
      return null;
    }
  });
}
