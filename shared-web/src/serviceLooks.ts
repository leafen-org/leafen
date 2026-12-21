// What the services' pages look by from the first, for their builds to put in
// the pages (shared-web/build/servicePage.mjs ServiceLook) and their screens
// to go on with: names alone, as the builds read this in node.
import { keptFirstNames } from "./keptFirst";

/**
 * The drive's and the office's: the look the person chose for the drive
 * (driveLook.ts), in the original's colors; Leafen's own set is for a browser
 * that asks for it.
 */
export const DRIVE_LOOK = {
  kept: keptFirstNames.driveLook,
  ask: "/drive/v3/settings?fields=appearance",
  answer: "appearance",
  palette: { kept: "leafen:drive:palette", among: ["leafen"], other: "original" },
};

/**
 * The messenger's: light or dark as this browser chose, and the theme of the
 * account, or of its workspace where the account has none (the messenger's
 * palette.ts), gray where neither chose one.
 */
export const MESSENGER_LOOK = {
  kept: "leafen-messenger-color-mode",
  mark: "mode" as const,
  palette: {
    kept: keptFirstNames.messengerTheme,
    other: "gray",
    ask: "/messenger/api/users.theme.get",
    answer: "theme",
    // A theme of one's own colors comes with them, kept for the screens to draw at once.
    also: { answer: "custom", kept: keptFirstNames.messengerCustomTheme, when: "custom" },
  },
};
