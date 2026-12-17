// The words right under the pages' own /pages/ that are no page's ID: the
// pages' places (Home, the lists and screens, the kinds of public link) and
// the words held for the server's doors there, such as its Notion-compatible
// APIs. The server's and the pages' screens read the same
// (internal/app/pages_address_space.go, web/src/lib/pagesAddressSpace.mjs);
// scripts/check-web-app-boundaries.mjs keeps the three lists one.

export const PAGES_PLACES = ["home", "my-tasks", "library", "people", "trash", "settings", "developers", "join",
  "workspace", "database", "apps", "site", "share", "form", "view", "app-guest"];

export const PAGES_HELD_WORDS = ["v1", "mcp", "admin", "p", "pages", "api", "account", "server", "setup", "login",
  "signup", "device", "oauth", "a", "assets", "search", "inbox", "new", "templates", "help"];

/** Whether what follows /pages/ in a path is one page's ID alone, as /p/<ID> names it: one part, none of the pages' words. */
export function pagesPageID(rest: string): boolean {
  if (rest === "" || rest.includes("/")) return false;
  let word = rest;
  try {
    word = decodeURIComponent(rest);
  } catch {
    return false;
  }
  return !word.includes("/") && word !== "." && word !== ".." && !PAGES_PLACES.includes(word) && !PAGES_HELD_WORDS.includes(word);
}
