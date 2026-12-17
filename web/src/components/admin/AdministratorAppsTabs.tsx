/**
 * Where Server admin › Apps opens, as an address's ?part= names it: the apps
 * installed here, "browse", the app market opened over the page as it
 * comes (the address its former Browse tab had, which notices and an app's
 * "not installed" page still name), or "plugins", the same market of the
 * page plugins ("플러그인 추가"), as a page plugin's "not installed" notice
 * opens it for an administrator of the server outside its organization.
 */
export type AppsTab = "installed" | "browse" | "plugins";
const PARTS: readonly AppsTab[] = ["installed", "browse", "plugins"];

/** The place an address's ?part= names, none for another word. */
export function appsTabNamed(name: string | null | undefined): AppsTab | undefined {
  return PARTS.find((tab) => tab === name);
}
