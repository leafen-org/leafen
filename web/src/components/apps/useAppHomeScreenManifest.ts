import { useEffect, useRef, useSyncExternalStore } from "react";
import { request } from "@/apiTransport";
import { appPlatformOperations } from "@/appPlatformWire.generated";
import { APP_TOUCH_ICON_HREF } from "@/lib/appIcons";
import { keepAppAddressForNotices, manifestForWindow, onceWindowStarted } from "@/lib/installedAppWindow";
import { isPackagedClient } from "@/lib/packagedClient";
import { rootPagesPath } from "@/lib/pagesAddressSpace.mjs";
import type { Session } from "@/types";

/**
 * While an app's screen is open, the page names that app's web app manifest
 * instead of Leafen's, so the browser's "install" puts the app itself on the
 * home screen; leaving the app names Leafen's again, of the look shown then
 * (theme-init.js).
 *
 * Safari takes a document's manifest once, the first one the page names, and
 * an iPhone's "홈 화면에 추가" goes by its name and start and by the touch
 * icon the page names when the person adds it: an app's page that named Leafen's
 * manifest first added the server, though it named the app's right after.
 * So a document opened at an app's address names no manifest
 * until the app's screen knows its own (home_screen_name.go); then this names
 * the app's and its icon — as a PNG, which a home screen takes — or, where
 * the person has none of it, Leafen's. A document Safari already holds
 * Leafen's manifest for keeps Leafen's icon, so what it adds is one thing,
 * Leafen, whole. And one that holds the app's is opened anew as the person
 * leaves the app, so a page of Leafen's or another app's adds itself, not
 * this app. An app whose picture is an SVG — its own or its drawn letter —
 * is drawn here as a PNG; a screen the server asks to (`keep`: an
 * administrator's, while none is kept) has the server keep that PNG, which
 * the manifest then names first, as Safari's share
 * sheet and home screen take only a PNG at a web address
 * (app_platform_home_screen_drawn.go).
 */
export function useAppHomeScreenManifest(appManifestUrl: string | undefined, settled: boolean, name = "",
  keep?: { session: Session; installId: string }) {
  const manifestUrl = appManifestUrl && manifestForWindow(appManifestUrl);
  const keepRef = useRef(keep);
  keepRef.current = keep;
  useEffect(() => {
    if (!manifestUrl) {
      if (settled) nameLeafenManifest();
      return undefined;
    }
    let live = true;
    const ownsDocument = documentManifest === null || documentManifest === manifestUrl;
    // The app's own address, /apps/<slug>, read in the root's form as the window may have it under /pages/.
    const appPath = rootPagesPath(window.location.pathname).split("/").slice(0, 3).join("/");
    const callOff = onceWindowStarted(() => nameManifest(manifestUrl));
    keepAppAddressForNotices();
    if (ownsDocument) {
      void appHomeScreenLook(manifestUrl, keepRef.current).then((look) => {
        if (live && look) nameHomeScreenLook(look.title, look.icon, look.title);
      });
    }
    return () => {
      live = false;
      callOff();
      nameLeafenManifest();
      if (!ownsDocument) return;
      nameHomeScreenLook(leafenLook.title, leafenLook.icon, leafenLook.cardTitle);
      // Read once the address has moved on: a new look of the same app stays.
      if (keepsFirstManifest()) {
        window.setTimeout(() => {
          const path = rootPagesPath(window.location.pathname);
          if (path !== appPath && !path.startsWith(`${appPath}/`)) window.location.reload();
        }, 0);
      }
    };
  }, [manifestUrl, settled]);
  // What "홈 화면에 추가" adds from here, for its sheet (OpenInAppBand): this
  // app, by its name, unless the tab keeps Leafen's manifest from a page of
  // Leafen's it came from, and must be opened anew at the app's address.
  useEffect(() => {
    if (!manifestUrl) return undefined;
    setHomeScreenTarget({ name, reopen: documentManifest !== manifestUrl && keepsFirstManifest() });
    return () => setHomeScreenTarget(null);
  }, [manifestUrl, name]);
}

/** The app a page's "홈 화면에 추가" adds, while an app's screen is open: its name, and whether the tab must open it anew first. */
export type AppHomeScreenTarget = { name: string; reopen: boolean };

let homeScreenTarget: AppHomeScreenTarget | null = null;
const homeScreenTargetListeners = new Set<() => void>();

function setHomeScreenTarget(target: AppHomeScreenTarget | null) {
  homeScreenTarget = target;
  for (const listener of homeScreenTargetListeners) listener();
}

/** The app "홈 화면에 추가" adds now, or null on Leafen's own pages. */
export function useAppHomeScreenTarget(): AppHomeScreenTarget | null {
  return useSyncExternalStore((listener) => {
    homeScreenTargetListeners.add(listener);
    return () => homeScreenTargetListeners.delete(listener);
  }, () => homeScreenTarget, () => null);
}

/**
 * Whether this is a WebKit browser's tab, which keeps a document's first
 * manifest and can add the page to a home screen or the Dock — not Chromium
 * (which names itself after WebKit too and reads a manifest anew), an
 * installed web app, or Leafen's own apps.
 */
function keepsFirstManifest(): boolean {
  const agent = navigator.userAgent;
  const standalone = window.matchMedia?.("(display-mode: standalone)").matches
    || (navigator as Navigator & { standalone?: boolean }).standalone === true;
  return !standalone && !isPackagedClient() && /AppleWebKit\//u.test(agent) && !/(Chrome|Chromium)\//u.test(agent);
}

const leafenManifests = { light: "/manifest.webmanifest", dark: "/manifest-dark.webmanifest" };

function headElement<T extends HTMLElement>(selector: string, make: () => T): T {
  const found = document.head.querySelector<T>(selector);
  if (found) return found;
  const made = make();
  document.head.appendChild(made);
  return made;
}

/** The manifest the document named first, which Safari keeps for it (null: none yet). */
let documentManifest: string | null = typeof document === "undefined" ? null
  : document.head.querySelector('link[rel="manifest"]')?.getAttribute("href") ?? null;

/**
 * Leafen's own name and icon for a home screen, as the server's document gave
 * them, and the title of its link card, which Safari's share sheet heads
 * itself with, over the icon a home screen takes.
 */
const leafenLook = {
  title: typeof document === "undefined" ? "" : document.head.querySelector('meta[name="apple-mobile-web-app-title"]')?.getAttribute("content") ?? "",
  icon: APP_TOUCH_ICON_HREF,
  cardTitle: typeof document === "undefined" ? "" : document.head.querySelector('meta[property="og:title"]')?.getAttribute("content") ?? "",
};

function nameManifest(href: string) {
  const link = headElement('link[rel="manifest"]', () => {
    const made = document.createElement("link");
    made.rel = "manifest";
    made.dataset.light = leafenManifests.light;
    made.dataset.dark = leafenManifests.dark;
    return made;
  });
  link.setAttribute("href", href);
  documentManifest ??= href;
}

function nameLeafenManifest() {
  nameManifest(document.documentElement.dataset.theme === "dark" ? leafenManifests.dark : leafenManifests.light);
}

/**
 * The name and icon a home screen takes from the page, and the title its
 * share sheet heads itself with (the link card's), so the sheet the person
 * goes through to "홈 화면에 추가" names what it adds.
 */
function nameHomeScreenLook(title: string, icon: string, cardTitle: string) {
  if (title) {
    headElement('meta[name="apple-mobile-web-app-title"]', () => {
      const made = document.createElement("meta");
      made.name = "apple-mobile-web-app-title";
      return made;
    }).setAttribute("content", title);
  }
  if (cardTitle) {
    for (const card of document.head.querySelectorAll('meta[property="og:title"], meta[name="twitter:title"]')) card.setAttribute("content", cardTitle);
  }
  headElement('link[rel="apple-touch-icon"]', () => {
    const made = document.createElement("link");
    made.rel = "apple-touch-icon";
    return made;
  }).setAttribute("href", icon);
}

/**
 * The app's short name and its icon for a home screen, from its manifest: a
 * PNG or JPEG as it is — the one the server keeps of an SVG first — any
 * other picture (an SVG, the first letter Leafen draws for an app without
 * one) drawn as a PNG, 180px square as Safari's touch icons are, and, from
 * an administrator's screen, kept by the server, whose address then stands
 * for it.
 */
async function appHomeScreenLook(manifestUrl: string, keep?: { session: Session; installId: string }): Promise<{ title: string; icon: string } | null> {
  try {
    const response = await fetch(manifestUrl, { credentials: "omit" });
    if (!response.ok) return null;
    const manifest = await response.json() as { short_name?: string; name?: string; icons?: { src?: string; type?: string }[] };
    const title = manifest.short_name || manifest.name || "";
    const icons = (manifest.icons ?? []).filter((entry) => entry.src);
    const picture = icons.find((entry) => entry.type === "image/png" || entry.type === "image/jpeg");
    if (picture?.src) return { title, icon: picture.src };
    const icon = icons[0];
    if (!icon?.src) return { title, icon: leafenLook.icon };
    const drawn = await drawnTouchIcon(icon.src);
    if (!drawn) return { title, icon: leafenLook.icon };
    if (keep && await keptDrawnIcon(keep, drawn.blob)) return { title, icon: `${icon.src}&png=1` };
    return { title, icon: drawn.url };
  } catch {
    // An app's home screen look is a nicety; unread, Leafen's stays.
    return null;
  }
}

/** Whether the server kept the PNG drawn of the app's SVG picture. */
async function keptDrawnIcon(keep: { session: Session; installId: string }, picture: Blob | null): Promise<boolean> {
  if (!picture) return false;
  try {
    await request(appPlatformOperations.keepHomeScreenIcon.path.replace("{installId}", encodeURIComponent(keep.installId)), {
      method: appPlatformOperations.keepHomeScreenIcon.method, headers: { "content-type": "image/png" }, body: picture,
    }, keep.session);
    return true;
  } catch {
    return false;
  }
}

async function drawnTouchIcon(src: string): Promise<{ url: string; blob: Blob | null } | null> {
  const image = new Image();
  image.decoding = "async";
  image.src = src;
  try {
    await image.decode();
  } catch {
    return null;
  }
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 180;
  const context = canvas.getContext("2d");
  if (!context) return null;
  context.drawImage(image, 0, 0, 180, 180);
  try {
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
    return { url: canvas.toDataURL("image/png"), blob };
  } catch {
    return null;
  }
}
