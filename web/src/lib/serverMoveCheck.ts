import { reloadWhenAtRest } from "./reloadAtRest";
import { profileAddress, subscribeProfiles } from "./profileRegistry";
import { serverIdentity, serverOrigin, serverPath } from "./serverOrigin";

export { forwardedTo, signInMayGoTo } from "../../../shared-web/src/forwardedAddress";

const ASK_EVERY_MS = 30_000;
let lastAsked = 0;

/**
 * An app window's signed-in requests fail outright at an address its server
 * left: the forward can't answer the question those requests ask first. So a
 * request that went unanswered asks, now and then, in the one way that a
 * forward does answer; starting again then moves the app's profile there
 * (addressChangeFollow.ts).
 */
export function askWhetherServerMoved() {
  const now = Date.now();
  if (now - lastAsked < ASK_EVERY_MS) return;
  lastAsked = now;
  void fetch(serverPath("/api/leafen/v1/runtime-config"), { cache: "no-store" }).then((answer) => {
    if (answer.redirected) reloadWhenAtRest({ shown: true, why: "server-moved" });
  }, () => undefined);
}

/**
 * Has a page of the app's start again at its server's new address once its
 * profile followed the server there, in this page or another of the app's:
 * at the earlier one nothing may answer it any more.
 */
export function followProfileAddress(): void {
  subscribeProfiles(() => {
    if (profileAddress(serverIdentity()) !== serverOrigin()) reloadWhenAtRest({ shown: true, why: "server-moved" });
  });
}
