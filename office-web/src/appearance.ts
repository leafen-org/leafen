// Light or dark, as the person chose for the drive (its settings' display
// mode: light, dark, or the device's), which the office follows as one
// screen with it. What was read last is kept in this browser, so a page
// opens as it will stay; a home follows a choice made meanwhile as it is
// come back to, and an editor, whose engine takes the theme as it starts,
// keeps the one it opened with.
import { useEffect } from "react";
import { driveSettings } from "./driveSettings";

type Appearance = "light" | "dark" | "system";

const keptAt = (userId: string) => `leafen:office:appearance:${encodeURIComponent(userId)}`;
const systemDark = () => window.matchMedia("(prefers-color-scheme: dark)");

/** A file published to the web reads light whoever reads it, as the original's page of one (PublishedPage.tsx). */
const readsLight = () => window.location.pathname.startsWith("/office/p/");

/** Draws the page as was last read for the person, or as the device is where nothing was. */
export function showAppearance(userId: string): void {
  const chosen = window.localStorage.getItem(keptAt(userId)) as Appearance | null;
  const root = document.documentElement;
  const dark = chosen === "dark" || (chosen !== "light" && systemDark().matches);
  root.dataset.theme = dark && !readsLight() ? "dark" : "light";
  // The colours are the original's; Leafen's set, kept for one who asks for it in this browser, as the drive's.
  root.dataset.palette = window.localStorage.getItem("leafen:drive:palette") === "leafen" ? "leafen" : "original";
}

let reading: Promise<void> = Promise.resolve();
/** Once the person's choice is read, or it wasn't in a moment: what an engine takes its theme after. */
export const appearanceRead = (): Promise<void> => Promise.race([reading, new Promise<void>((done) => window.setTimeout(done, 1500))]);

/** Follows the person's choice: as the page opens, and on a home (`live`) as it is come back to or the device turns. */
export function useAppearance(userId: string, live: boolean): void {
  useEffect(() => {
    showAppearance(userId);
    if (!userId) return;
    const read = () => {
      reading = driveSettings()
        .then(({ appearance: chosen }) => {
          if (!chosen) return;
          window.localStorage.setItem(keptAt(userId), chosen);
          showAppearance(userId);
        })
        .catch(() => undefined);
    };
    read();
    if (!live) return;
    const back = () => document.visibilityState === "visible" && read();
    const turned = () => showAppearance(userId);
    document.addEventListener("visibilitychange", back);
    systemDark().addEventListener("change", turned);
    return () => {
      document.removeEventListener("visibilitychange", back);
      systemDark().removeEventListener("change", turned);
    };
  }, [userId, live]);
}
