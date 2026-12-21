// Light or dark, as the person chose for the drive (shared-web driveLook.ts),
// which the office follows as one screen with it: drawn from the first as was
// read last here, then as the server says it; a home follows a choice made
// meanwhile as it is come back to, and an editor, whose engine takes the
// theme as it starts, keeps the one it opened with.
import { useEffect } from "react";
import { drawDriveLook, followDriveLook, keepDriveLook, keptDriveLook } from "@leafen/shared-web/driveLook";
import { driveSettings } from "./driveSettings";

/** A file published to the web reads light whoever reads it, as the original's page of one (PublishedPage.tsx). */
const readsLight = () => window.location.pathname.startsWith("/office/p/");

/** Draws the page as was last read for the person, or as the device is where nothing was. */
export const showAppearance = (userId: string): void => drawDriveLook(readsLight() ? "light" : (keptDriveLook(userId) ?? "system"));

let reading: Promise<void> = Promise.resolve();
/** Once the person's choice is read, or it wasn't in a moment: what an engine takes its theme after. */
export const appearanceRead = (): Promise<void> => Promise.race([reading, new Promise<void>((done) => window.setTimeout(done, 1500))]);

/** Follows the person's choice: as the page opens, and on a home (`live`) as it is come back to, another tab reads it or the device turns. */
export function useAppearance(userId: string, live: boolean): void {
  useEffect(() => {
    showAppearance(userId);
    if (!userId) return;
    const read = () => {
      reading = driveSettings()
        .then(({ appearance: chosen }) => {
          if (!chosen) return;
          keepDriveLook(userId, chosen);
          showAppearance(userId);
        })
        .catch(() => undefined);
    };
    read();
    if (!live) return;
    const back = () => document.visibilityState === "visible" && read();
    document.addEventListener("visibilitychange", back);
    const stop = followDriveLook(userId, () => showAppearance(userId));
    return () => {
      document.removeEventListener("visibilitychange", back);
      stop();
    };
  }, [userId, live]);
}
