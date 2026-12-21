import { PAGES_PATH } from "@/lib/router";
import { servicePathOf } from "../../../../shared-web/src/commonSignIn";

// Which app an address is of, by the path it answers under: a service's, an installed app's own under the platform's, the
// pages' for any other. No app is named here, so one to come is told apart the same way.

const pathOf = (address: string) => new URL(address).pathname;
const trimmed = (path: string) => (path.length > 1 && path.endsWith("/") ? path.slice(0, -1) : path);

/** The path an address's app answers under: "/drive/", "/a/quiz/", the pages'. */
export function appOf(address: string): string {
  const path = pathOf(address), service = servicePathOf(path);
  return service === "/a/" ? `/a/${path.split("/")[2] ?? ""}/` : service || PAGES_PATH;
}

/** Whether an address is its app's own entrance, as its icon on the start screen opens it, and no place within it. */
export const isEntrance = (address: string): boolean => trimmed(pathOf(address)) === trimmed(appOf(address));
