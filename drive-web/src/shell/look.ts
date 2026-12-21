// Light or dark on the drive's screens (shared-web driveLook.ts): as the
// person chose it, which the page was drawn in from the first
// (vite.config.ts servicePage) as this browser last read it.
import { useLayoutEffect } from "react";
import { drawDriveLook, followDriveLook, keepDriveLook, keptDriveLook, type Look } from "@leafen/shared-web/driveLook";
import { framed } from "../views/Framed";

/**
 * Draws the drive in the look the person chose and keeps it for the next
 * page, and follows a choice another tab reads and the device turning light
 * or dark.
 */
export function useLook(userId: string, look: Look): void {
  useLayoutEffect(() => {
    const asked = new URLSearchParams(window.location.search);
    // Leafen's own colours, the other set: ?palette=leafen once, kept in this browser; ?palette=original goes back.
    const palette = asked.get("palette");
    if (palette === "original" || palette === "leafen") window.localStorage.setItem("leafen:drive:palette", palette);
    // A framed dialog takes the theme of the page it is framed in, whose frame is see-through only so.
    const theme = framed ? asked.get("theme") : null;
    if (framed) document.documentElement.dataset.framed = "1";
    if (theme === "dark" || theme === "light") {
      drawDriveLook(theme);
      return undefined;
    }
    keepDriveLook(userId, look);
    drawDriveLook(look);
    return followDriveLook(userId, () => drawDriveLook(keptDriveLook(userId) ?? look));
  }, [userId, look]);
}
