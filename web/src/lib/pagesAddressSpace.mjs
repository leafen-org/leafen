// Everything of the pages has its address under the pages' own, /pages, as
// each of the server's apps has its own under its name, while the root's
// addresses the pages had before go on opening: a page at /pages/<ID> as at
// /p/<ID>, Home at /pages/home as at /home, a site at /pages/site/<slug> as
// at /site/<slug>. This module decides both sides of it for the screens, as
// internal/app/pages_address_space.go does for the server: what an address
// under /pages/ stands for (pagesPathAtRoot), which the app reads every
// address through, and the form the app makes the pages' addresses in
// (pagesAddress), which every link it makes goes through: under /pages/. A
// screen opened at one of the root's addresses goes on to its address under
// /pages/ (router.ts forwardOldPageAddress), and what reads the window's
// address reads it in the root's form (rootPagesPath).
//
// The words right under /pages/ are never a page's ID: /pages/home is Home,
// whatever page might have the ID "home", which its /p/ address opens. The
// server reads the same words (scripts/check-web-app-boundaries.mjs keeps the
// two lists one). It imports nothing, so that the server-free readers of
// page links (pageReferencePath.mjs) take it too.

const ENTRANCE = "/pages";
const PAGE_PREFIX = "/p/";

// The words right under /pages/ that name one of the pages' places, each
// standing for the root's address of the same name: Home, the lists and
// screens, and the kinds of public link.
export const PAGES_PLACES = ["home", "my-tasks", "library", "people", "trash", "settings", "developers", "join",
  "workspace", "database", "apps", "site", "share", "form", "view", "app-guest"];

// Words right under /pages/ that are no page's ID either: the server's doors
// to the Notion-compatible APIs and those held for what the pages may put
// there, the root's own that stay at the root among them. An address at one
// names nothing the screens open.
export const PAGES_HELD_WORDS = ["v1", "mcp", "admin", "p", "pages", "api", "account", "server", "setup", "login",
  "signup", "device", "oauth", "a", "assets", "search", "inbox", "new", "templates", "help"];

/** Whether the first part of what follows /pages/ in an address is one of the pages' words rather than a page's ID. */
export function pagesWord(rest) {
  const word = String(rest).split(/[/?#]/u, 1)[0];
  return word === "" || word === "." || word === ".." || PAGES_PLACES.includes(word) || PAGES_HELD_WORDS.includes(word);
}

/**
 * The root's path an address under /pages/ stands for — /pages/<ID> a
 * page's, /p/<ID>; /pages/<place>/… the place's, /<place>/… — or null for
 * any other: the pages' entrance itself, a held word's, anything below a
 * page's ID, and every address not under /pages/.
 */
export function pagesPathAtRoot(pathname) {
  if (!pathname.startsWith(`${ENTRANCE}/`)) return null;
  const rest = pathname.slice(ENTRANCE.length + 1);
  if (!rest) return null;
  const slash = rest.indexOf("/");
  const word = slash < 0 ? rest : rest.slice(0, slash);
  if (PAGES_PLACES.includes(word)) return `/${rest}`;
  if (pagesWord(word) || (slash >= 0 && slash < rest.length - 1)) return null;
  return `${PAGE_PREFIX}${rest}`;
}

/** A path read in the root's form: an address under /pages/ as the root's it stands for, any other as it is. */
export function rootPagesPath(pathname) {
  return pagesPathAtRoot(pathname) ?? pathname;
}

// Whether the server the app's links are for reads the pages' addresses
// under /pages/. The server the screens come from always does: they are its
// own. The desktop and phone apps bring their own screens to a server that
// may be a release older, which reads under /pages/ a page's ID alone and
// none of the rest — Home, settings, a share's, a site's, a form's or an
// invitation's —, and they make their links in the root's form for it
// (runtimeConfigService.ts says which, by the server's settings).
let serverReadsPagesAddresses = () => true;

/** Sets what says whether the server the app's links are for reads the pages' addresses under /pages/. */
export function setPagesAddressesRead(reads) {
  serverReadsPagesAddresses = reads;
}

/**
 * Whether the server the app's links are for reads the pages' addresses
 * under /pages/ (setPagesAddressesRead), its doors to the Notion-compatible
 * APIs there among them: one that doesn't has them at the root alone.
 */
export function pagesAddressesRead() {
  return serverReadsPagesAddresses();
}

// An app's address in the root's form, /apps/<slug>, which this document
// keeps the app at: its window was installed there before the pages'
// addresses moved (installedAppWindow.ts). Empty in any other window.
let appAtRoot = "";

/** Keeps an app's addresses, /apps/<slug> and everything under it, in the root's form in this document. */
export function keepAppAddressAtRoot(appPath) {
  appAtRoot = appPath;
}

/** Whether a path, in the root's form, is the app's this document keeps there (keepAppAddressAtRoot). */
export function appAddressKeptAtRoot(path) {
  return appAtRoot !== "" && (path === appAtRoot || path.startsWith(`${appAtRoot}/`));
}

/**
 * The part of a path that names a page, after /p/ or after /pages/ where no
 * word follows (pagesWord), running to the path's end, its query or its
 * anchor as the path has them; null for a path naming none.
 */
export function pagesPageAt(path) {
  if (path.startsWith(PAGE_PREFIX)) return path.slice(PAGE_PREFIX.length);
  if (path.startsWith(`${ENTRANCE}/`) && !pagesWord(path.slice(ENTRANCE.length + 1))) return path.slice(ENTRANCE.length + 1);
  return null;
}

/**
 * A path of the pages, written as the root's address — a page's /p/<ID>,
 * /home, /settings?section=…, /site/<slug> —, in the form the app makes the
 * pages' addresses in: under /pages/, /pages/<ID>, /pages/home,
 * /pages/settings?section=…, /pages/site/<slug>. Every address of the pages
 * the app hands out or moves to goes through it, copied links and the links
 * in its screens. Only the pages' paths move, and only where the address
 * under /pages/ is read back as the same (pagesPathAtRoot): a service's,
 * /account's or /server's stay as they are, as does the /p/ address of a page
 * whose ID is one of the pages' words (pagesWord) and anything below a page's
 * ID; one already under /pages/ is as it is, and an app's this window is
 * installed for stays the root's (keepAppAddressAtRoot). For a server that doesn't read
 * them there (setPagesAddressesRead) they are the root's instead, one
 * already under /pages/ going back to the root's it stands for.
 */
export function pagesAddress(rootPath) {
  const end = rootPath.search(/[?#]/u);
  const path = end < 0 ? rootPath : rootPath.slice(0, end);
  const rest = end < 0 ? "" : rootPath.slice(end);
  if (!serverReadsPagesAddresses()) return `${rootPagesPath(path)}${rest}`;
  if (appAddressKeptAtRoot(path)) return rootPath;
  let moved = null;
  if (path.startsWith(PAGE_PREFIX)) moved = `${ENTRANCE}/${path.slice(PAGE_PREFIX.length)}`;
  else if (path.startsWith("/") && PAGES_PLACES.includes(path.slice(1).split("/", 1)[0])) moved = `${ENTRANCE}${path}`;
  if (moved === null || pagesPathAtRoot(moved) !== path) return rootPath;
  return `${moved}${rest}`;
}

/**
 * A link to a page as a text, a title or a picture keeps it: a path under
 * /pages/ in the root's form, /p/<ID>, its query and anchor kept; any other
 * link as it is. The server keeps such links so (pagesLinkAtRoot in
 * internal/app/pages_address_space.go), and what hands one out — a link's
 * address on the screen, a copy, an API's answer — makes it the page's
 * address (pagesAddress).
 */
export function pagesLinkToKeep(link) {
  return link.startsWith(`${ENTRANCE}/`) && !pagesWord(link.slice(ENTRANCE.length + 1))
    ? `${PAGE_PREFIX}${link.slice(ENTRANCE.length + 1)}` : link;
}

/** A page's address, its ID as given (escaped or not, as the caller writes it), in the form the app makes it. */
export function pagesPagePath(id) {
  return pagesAddress(`${PAGE_PREFIX}${id}`);
}
