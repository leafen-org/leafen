import { administratorErrorCodes } from "@/administratorWire.generated";
import { errorField } from "./errorField";

// The codes the server refuses a change with while it takes none of its own:
// its data moved to another server, it is a standby, or it waits for its
// backup place while its standby may take over
// (internal/app/server_changes_elsewhere.go). It answers, and reads as before.
const TAKES_NO_CHANGES = new Set<string>([
  administratorErrorCodes.serverMoved, administratorErrorCodes.serverStandby, administratorErrorCodes.serverPaused,
]);

/** Whether an answer's code is the server's refusal of a change it takes none of now, a service's among them (server_standby). */
export function refusesChanges(code: unknown): boolean {
  return typeof code === "string" && (TAKES_NO_CHANGES.has(code) || TAKES_NO_CHANGES.has(`LEAFEN_${code.toUpperCase()}`));
}

/** Whether a failure is that refusal: the server is there, and the change isn't for it. */
export function changeRefusedHere(error: unknown): boolean {
  return refusesChanges(errorField(error, "code"));
}

/** Whether it is one no wait here mends: the server's data is another's, not only paused. */
export function changeGoesElsewhere(error: unknown): boolean {
  return changeRefusedHere(error) && errorField(error, "code") !== administratorErrorCodes.serverPaused;
}
