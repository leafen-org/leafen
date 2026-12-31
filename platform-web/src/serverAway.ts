// The refusals of a server that takes no changes of its own
// (internal/app/server_changes_elsewhere.go): its data moved to another
// server, it is paused, or it is a standby. Whatever was refused so — an
// action of an app's screen, a press in one of Leafen's windows over it —, the
// band that says where to go on comes with the refusal (serverBand.ts), not at
// the next look at the server's standing.
import { lookAtServerStandingNow } from "@leafen/shared-web/serverStanding";

const codes = new Set(["server_moved", "server_paused", "server_standby"]);
const listeners = new Set<() => void>();

/** Hears of each refusal for that reason: a page that doesn't follow the server's standing looks at it then. */
export function onAway(listener: () => void): void {
  listeners.add(listener);
}

/** Whether a refusal's code is one of those, the standing looked at at once where it is. */
export function noteAway(code: string): boolean {
  if (!codes.has(code)) return false;
  lookAtServerStandingNow();
  for (const listener of listeners) listener();
  return true;
}
