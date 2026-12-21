// Light or dark as the person chose it for the drive (its settings'
// appearance: light, dark, or the device's), which the office's screens
// follow too, as one place with it. It is the person's on the server, apart
// from the pages' and the messenger's, which each browser keeps for itself.
// What was read of it last is kept in this browser (keptFirst.ts), so a page
// is drawn in it from the first (shared-web/classic/first-look.js) and not in
// another look until the server has said it: the drive and the office keep
// what they read, and the start screen, where they are opened from, reads it
// ahead (readDriveLook).
import type { Session } from "./authWire.generated";
import { followKeptFirst, keepFirst, keptFirst } from "./keptFirst";
import { DRIVE_LOOK } from "./serviceLooks";
import { fetchSignedIn } from "./signedInRequests";

export type Look = "light" | "dark" | "system";

const systemDark = () => window.matchMedia("(prefers-color-scheme: dark)");
const isLook = (look: unknown): look is Look => look === "light" || look === "dark" || look === "system";

/** The look as last read for the person here; null where none was. */
export function keptDriveLook(userId: string): Look | null {
  const look = keptFirst("driveLook", userId);
  return isLook(look) ? look : null;
}

/** Keeps the look the server said the person has. */
export function keepDriveLook(userId: string, look: unknown): void {
  if (isLook(look)) keepFirst("driveLook", userId, look);
}

/** Draws the page in a look, in the colors' set this browser chose. */
export function drawDriveLook(look: Look): void {
  const root = document.documentElement;
  root.dataset.theme = look === "dark" || (look === "system" && systemDark().matches) ? "dark" : "light";
  root.dataset.palette = window.localStorage.getItem(DRIVE_LOOK.palette.kept) === "leafen" ? "leafen" : "original";
}

/** Calls `changed` as another tab reads another look for the person, or the device turns light or dark; answers the way to stop. */
export function followDriveLook(userId: string, changed: () => void): () => void {
  const stop = followKeptFirst("driveLook", userId, changed);
  systemDark().addEventListener("change", changed);
  return () => {
    stop();
    systemDark().removeEventListener("change", changed);
  };
}

/** Reads the person's look ahead and keeps it, for a screen the drive and the office are opened from. */
export async function readDriveLook(session: Session, signal?: AbortSignal): Promise<void> {
  const answer = await fetchSignedIn(DRIVE_LOOK.ask, { signal }, session);
  if (!answer.ok) return;
  keepDriveLook(session.user.id, ((await answer.json()) as { appearance?: unknown }).appearance);
}
