// A page's address in a form other than the app's own /p/<ID>, and the
// app's address it opens as.
import { pagesAddress, pagesPathAtRoot, pagesPagePath } from "./pagesAddressSpace.mjs";

// Notion's link to a page, as Notion's servers answer each, so a link a
// person brings from Notion opens here:
// notion.so takes the path's last piece — the page's ID with its dashes or
// without, or a title, a dash and the 32 digits — after the workspace's name
// or alone, and moves it to its app's /p/ with the same path, which its app
// opens. Read only where the path is none of the app's own screens
// (appAddressForm's `ownScreen`): a share's, a form's or a person's address
// may end in an ID too.
const NOTION_PAGE_PATH = /^(?:\/p)?(?:\/[^/]+)?\/((?:[^/]*-)?[0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\/?$/u;
// A /p/ address naming its page by the UUID's 32 hexadecimal digits without
// dashes alone — as this server's API names a page or a database (a
// mention's url, MCP's) and as Notion's links do. One with a title before
// the digits (/p/Title-ID) is not read here: some of this server's own IDs
// end so too — a database template's database and rows, "starter-<32 hex>",
// and any ID given through the API — and such an address names that ID
// whole, which only the server can tell (2026-11-23: a template's database
// at its own address went to the dashed digits and opened nothing). The
// server redirects a titled address that names none of its IDs to the
// dashed one before the app loads (page_address_title_form.go), and the
// page link route reads one the app was opened at all the same.
const NOTION_FORM_PAGE_PATH = /^\/p\/([0-9a-f]{32})$/;

// Every reader on the server puts a UUID's dashes back before it looks
// (normalizeNotionUUIDRequest), so the dashed ID names what the 32 digits
// name.
function withUuidDashes(id: string) {
  if (!/^[0-9a-f]{32}$/.test(id)) return id;
  return `${id.slice(0, 8)}-${id.slice(8, 12)}-${id.slice(12, 16)}-${id.slice(16, 20)}-${id.slice(20)}`;
}

/**
 * The app's path for a page named under the pages' own address, as agents'
 * answers and page Markdown name it (/pages/ID; pagesAddressSpace.mjs), or as
 * a link in Notion's form names it (/ID, /Title-ID, /workspace/ID and the
 * same after /p/, the ID with or without its dashes), or null for any other
 * path (2026-10-16: an agent's link to a page didn't open; 2026-12-02: /ID
 * with the dashes said the page was not found). A title before the digits
 * stays, as /p/Title-ID does (NOTION_FORM_PAGE_PATH).
 * `ownScreen` tells a path that is one of the app's own screens, which keeps
 * its meaning. The ID takes its dashes back from the
 * start, before the page has loaded: the browser keeps a page's icon for the
 * addresses it had while it loaded, and one the app moved from afterwards —
 * the page link route's answer, which names the page by its dashed ID —
 * kept Leafen's mark in its history and bookmarks (2026-11-23, Chrome and
 * Edge 158). The page
 * link route asks the server which page a public ID opens, which the dashed
 * ID answers as the 32 digits did.
 */
export function pagePathForOldPath(pathname: string, ownScreen: (pathname: string) => boolean = () => false): string | null {
  const atRoot = pagesPathAtRoot(pathname);
  if (atRoot !== null && !atRoot.startsWith("/p/")) return null;
  const path = atRoot ?? pathname;
  const match = NOTION_FORM_PAGE_PATH.exec(path) ?? (ownScreen(path) ? null : NOTION_PAGE_PATH.exec(path));
  if (match) return pagesPagePath(withUuidDashes(match[1]));
  return atRoot;
}

// The IDs an address names besides its page's: the page, row or database
// its peek shows (`p`) and the view it shows (`v`).
const ADDRESS_ID_PARAMS = ["p", "v"];

/**
 * An address in the app's own form, read where the app is opened at one and
 * where it goes to one: one of the pages' addresses under /pages/ as the
 * root's it stands for (pagesAddressSpace.mjs), its page's path
 * (pagePathForOldPath), in the form the app makes the pages' addresses in
 * (pagesAddress), and the peek and view it names with the UUID's dashes
 * back. Every move in the app goes by it, so a path written as the root's
 * address anywhere in the app goes to the address in that form. Named by the 32 digits
 * alone, as Notion's own addresses name them, so such a link opens here too
 * (`?p=<32 hex>&pm=s` names an inline database's, a row's or a sub-page's
 * side peek), a peek opened nothing (an inline database's stood
 * empty, a page's never opened) and a view was passed over for the one last
 * chosen. A block's anchor is read in either form where it is read
 * (blockLinkTarget).
 */
export function appAddressForm(url: URL, ownScreen?: (pathname: string) => boolean): URL {
  url.pathname = pagesAddress(pagePathForOldPath(url.pathname, ownScreen) ?? pagesPathAtRoot(url.pathname) ?? url.pathname);
  for (const name of ADDRESS_ID_PARAMS) {
    const id = url.searchParams.get(name);
    if (id && id !== withUuidDashes(id)) url.searchParams.set(name, withUuidDashes(id));
  }
  return url;
}
