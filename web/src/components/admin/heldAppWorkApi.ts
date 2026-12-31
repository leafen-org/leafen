import { fetchFromPlatform, platformAnswers } from "@/lib/appPlatform";
import type { Session } from "@/types";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";
import { platformAnswered as answered } from "./platformAnswered";

/**
 * What of the apps waits for an administrator to say that this server does it,
 * as another server may do it too (internal/platform/later_admin.go): how much,
 * whether any of it is work at set times or kept running, and whether they said
 * to leave it.
 */
export type HeldAppWork = { laterHeld: number; workHeld: boolean; laterStopped: boolean };

/** How it stands on the server, null on one without the platform. */
export async function readHeldAppWork(session: Session): Promise<HeldAppWork | null> {
  if (!await platformAnswers()) return null;
  return answered<HeldAppWork>(await fetchFromPlatform("/a/_platform/api/admin/later", {}, session));
}

/** Whether this server does what its apps do on their own, where another server may do it too. */
export async function answerHeldAppWork(session: Session, run: boolean) {
  return answered<HeldAppWork>(await fetchSignedIn("/a/_platform/api/admin/later", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ run }),
  }, session));
}
