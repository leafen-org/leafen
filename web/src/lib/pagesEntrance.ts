import { isPackagedClient, servicesInAppWindow } from "./packagedOrigins";
import { workspaceCreateAsked, workspaceOpenAsked } from "./startAsks";
import { homeAddressAt } from "./workspaceHomeAddress";

export { HOME_PATH } from "./workspaceHomeAddress";

/**
 * The pages' entrance: where the service chooser's "페이지" card goes, in the
 * browser and from the Mac and Windows app's window alike. Entered here, the
 * pages open on the workspace's start page (useStartPage), and Home takes its
 * workspace's own address (lib/workspaceHomeAddress.ts) when there is none; a
 * move inside the pages to their start comes here too, and so does a start that hands the pages something to do —
 * an account to sign out through its own page, here, one after another or at
 * another server's request (useProductSignOut.ts) — which the chooser at the
 * root has no part in. The pages' own addresses — Home's, a page's, a
 * site's — are under it too (/pages/home, /pages/<ID>, /pages/site/<slug>,
 * pagesAddressSpace.mjs), the root's going on to them.
 */
export const PAGES_PATH = "/pages";

const atRoot = (pathname: string) => pathname === "/" || pathname === "";

/** Whether this page shows in a window of its own, an app a browser installed from the pages' manifest. */
const installedWindow = () => typeof window !== "undefined" && window.matchMedia?.("(display-mode: standalone)").matches === true;

/**
 * Whether the root here is the server's service chooser, which shows its
 * services side by side (components/serviceChooser): a browser's tab is, and
 * the Mac and Windows app's window, whose start screen it is. A phone's app
 * is one app a service and opens its pages there, and so are the pages
 * installed as an app — from a computer's browser, or added to a phone's
 * home screen —, whose window opens at the root where it was installed
 * before its start was the pages' entrance.
 */
export function chooserAtRoot(): boolean {
  return isPackagedClient() ? servicesInAppWindow() : !installedWindow();
}

/** Whether a path opens the pages' start: their entrance, and the root where it isn't the chooser. */
export function pagesStartAt(pathname: string): boolean {
  return pathname === PAGES_PATH || pathname === `${PAGES_PATH}/` || (atRoot(pathname) && !chooserAtRoot());
}

/**
 * Whether a signed-in landing that names no place of its own lands on the
 * service chooser at this address (a first language just settled,
 * firstAdministratorStart.ts): in a browser, at the bare root and at the
 * address of a sign-in's own step it came by — a first setup's, a device
 * code's, the sign-in's or sign-up's. At the pages' own start — their
 * entrance or Home — it opens the pages.
 */
export function landsOnChooser(pathname: string): boolean {
  return chooserAtRoot() && !pagesStartAt(pathname) && !homeAddressAt(pathname);
}

/**
 * The pages' entrance an address at the chooser's root stands for, or null:
 * a root that names something of the pages in its search — a workspace, a
 * teamspace's settings, an export's file, a consent to answer (the links the
 * server makes, person_links.go) — or that a start was asked to open a
 * workspace at, or to make one (another account's switch, an invitation just
 * taken, lib/startAsks.ts), goes to the pages, the rest of the address
 * kept. Links made before the root was the chooser open where they did.
 */
export function pagesAddressAtRoot(address: { pathname: string; search: string; hash: string }): string | null {
  if (!chooserAtRoot() || !atRoot(address.pathname)) return null;
  if (address.search.length <= 1 && !workspaceOpenAsked() && !workspaceCreateAsked()) return null;
  return `${PAGES_PATH}${address.search.length > 1 ? address.search : ""}${address.hash}`;
}

/**
 * Where a sign-in that let its account into the pages goes on (an account an
 * invitation made, already in what it was invited to): a place of its own, or
 * the pages' entrance where it names none — not the root's chooser.
 */
export function pagesInPlaceOfRoot(path: string): string {
  return chooserAtRoot() && atRoot(path) ? PAGES_PATH : path;
}

/** Whether the server's service chooser shows at this address (a browser's or the Mac app window's bare root). */
export function chooserAt(address: { pathname: string; search: string; hash: string }): boolean {
  return chooserAtRoot() && atRoot(address.pathname) && pagesAddressAtRoot(address) === null;
}
