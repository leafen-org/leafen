import { LeafenApiError } from "@/apiTransport";
import { appPlatformErrorCodes, type AppSession, type UsableApp } from "@/appPlatformWire.generated";
import { loadSession } from "@/lib/authSessionStore";
import type { Session } from "@/types";
import { pluginApp, warmKept } from "../../../../shared-web/src/appFilesKept";
import { keepFirst, keptFirst } from "../../../../shared-web/src/keptFirst";
import { openAppSession } from "./appSessions";
import { chosenAppTenancy } from "./appTenancyChoice";
import { lastUsableApps, listUsableApps, readUsableAppsAtStart } from "./useUsableApps";

// What an app's own page asks the server as it opens: the apps the person may
// use, which say what the address's app is and in which organizations, and a
// session of the one that opens. Asked one after the other, each waited for a
// round trip to the server of its own. The session is asked for beside the
// list instead, for the install the app is likely to open with: the one the
// page's list named a moment ago, else the one the person opened it with here
// last. The list still decides: a session of another install or organization
// than it leads to is let go of, and nothing of the app is drawn before the
// server answered both. At an app's address both are asked for as the page
// starts, beside its code (startAppAhead.ts).

/** An install of the app in an organization: what a session opens. */
type Place = Pick<UsableApp, "installId" | "tenancyKey">;
type Opening = { slug: string; token: string; at: number; listed: Promise<UsableApp[]>; ahead?: Place & { session: Promise<AppSession> } };

/** How long what was asked as the page started waits for its screen. */
const AHEAD_MS = 15_000;
/** The apps remembered here, and the organizations of each, the last opened first. */
const MOST_APPS = 50;
const MOST_PLACES = 4;

let started: Opening | null = null;

type Opened = Record<string, Place[]>;
const isPlace = (place: Place | null) => typeof place?.installId === "string" && typeof place.tenancyKey === "string";

function openedBefore(userId: string): Opened {
  try {
    const kept = JSON.parse(keptFirst("appsOpened", userId) ?? "{}") as Opened;
    return Object.fromEntries(Object.entries(kept ?? {}).filter(([, places]) => Array.isArray(places) && places.every(isPlace)));
  } catch {
    return {};
  }
}

function rememberOpened(userId: string, slug: string, change: (places: Place[]) => Place[]): void {
  // Signed out meanwhile, nothing of theirs is written here again.
  if (loadSession()?.user.id !== userId) return;
  const { [slug]: before = [], ...others } = openedBefore(userId);
  const places = change(before);
  keepFirst("appsOpened", userId, JSON.stringify(Object.fromEntries([...(places.length ? [[slug, places] as const] : []), ...Object.entries(others)].slice(0, MOST_APPS))));
}

const inTenancy = <T extends Place>(places: readonly T[], tenancy: string) => places.find((place) => place.tenancyKey === tenancy) ?? places[0];

/** The install the app is likely to open with; none for one never seen here, nor once apps changed, till they are read again. */
function likely(session: Session, slug: string, tenancy: string): Place | undefined {
  const last = lastUsableApps(session);
  return last ? inTenancy(last.filter((app) => app.slug === slug), tenancy) ?? inTenancy(openedBefore(session.user.id)[slug] ?? [], tenancy) : undefined;
}

function begin(session: Session, slug: string, tenancy: string, listed: Promise<readonly UsableApp[]>): Opening {
  const place = likely(session, slug, tenancy);
  // What the browser kept of its files is looked into for the first time beside the asking too.
  if (place) warmKept(pluginApp(place.installId));
  const opening: Opening = {
    slug, token: session.token, at: Date.now(),
    listed: listed.then((apps) => apps.filter((app) => app.slug === slug)),
    ...(place ? { ahead: { ...place, session: openAppSession(session, place.installId, place.tenancyKey) } } : {}),
  };
  opening.listed.catch(() => undefined);
  opening.ahead?.session.catch(() => undefined);
  return opening;
}

/** Asks for what the app at the address opens with as the page starts, for the screen that comes to draw it. */
export function startOpening(session: Session, slug: string): void {
  if (started?.slug === slug && started.token === session.token) return;
  started = begin(session, slug, chosenAppTenancy(slug), readUsableAppsAtStart(session));
}

/** One opening of the app for its screen: the one asked for as the page started, once, or one begun now. */
export function openingOf(session: Session, slug: string, tenancy: string): AppOpening {
  const ahead = started;
  started = null;
  const opening = ahead?.slug === slug && ahead.token === session.token && Date.now() - ahead.at < AHEAD_MS
    ? ahead : begin(session, slug, tenancy, listUsableApps(session).then(({ apps }) => apps));
  return {
    likely: opening.ahead?.tenancyKey ?? "",
    listed: opening.listed.then((named) => {
      if (!named.length) rememberOpened(session.user.id, slug, () => []);
      return named;
    }),
    async session({ installId, tenancyKey }) {
      const { ahead } = opening;
      const asked = ahead?.installId === installId && ahead.tenancyKey === tenancyKey ? ahead.session : null;
      // A session opens one frame: opened again, the app has one of its own.
      if (asked) delete opening.ahead;
      const opened = await (asked?.catch((failure: unknown) => {
        // Refused before the list that names it was read: asked again now that it is.
        if (failure instanceof LeafenApiError && failure.code !== appPlatformErrorCodes.consentNeeded) return openAppSession(session, installId, tenancyKey);
        throw failure;
      }) ?? openAppSession(session, installId, tenancyKey));
      rememberOpened(session.user.id, slug, (places) => [{ installId, tenancyKey }, ...places.filter((place) => place.tenancyKey !== tenancyKey)].slice(0, MOST_PLACES));
      return opened;
    },
  };
}

export type AppOpening = {
  /** The organization of the session asked for ahead, "" for none. */
  likely: string;
  /** The app the address names, in each organization the person may use it in; none for no such app. */
  listed: Promise<UsableApp[]>;
  /** A session of it in one of those. */
  session: (place: Place) => Promise<AppSession>;
};
