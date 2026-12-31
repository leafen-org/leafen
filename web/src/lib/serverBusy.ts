// A request the server refused for now is asked again by one rule for every
// app on the server (shared-web/src/serverBusy.ts); the documents read it
// here. Such a refusal reads as the server away while it lasts
// (serverAnswers.ts, serverReach.ts isServerUnreachable), as a busy one always
// did: what waits for the server goes once it takes requests again.
import { saysRefusedForNow } from "../../../shared-web/src/serverBusy";
import { errorField } from "./errorField";

export * from "../../../shared-web/src/serverBusy";

/** Whether a failure is the server's refusal for now, which did none of the request. */
export function isRefusedForNow(error: unknown): boolean {
  return saysRefusedForNow(errorField(error, "code"), errorField(error, "retryAfter") !== undefined);
}
