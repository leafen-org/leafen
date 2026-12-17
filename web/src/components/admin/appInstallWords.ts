import type { AppInstalledRef } from "@/appPlatformWire.generated";

/**
 * What installing a package does to the app installed, of either kind, as the
 * server reckons the versions: to a later version, the same version again, an
 * earlier one, or nothing at all for the very package installed.
 */
export type AppChange = NonNullable<AppInstalledRef["change"]>;

// A review's words by what installing it does to the installed app; the
// check it waits for says the same action as its button.
export const changeWords: Record<AppChange, { title: string; from: string; action: string; acknowledge: string }> = {
  update: { title: "apps.review.updateTitle", from: "apps.review.updateFrom", action: "apps.review.update", acknowledge: "apps.review.acknowledgeFirstUpdate" },
  reinstall: { title: "apps.review.reinstallTitle", from: "apps.review.reinstallFrom", action: "apps.review.reinstall",
    acknowledge: "apps.review.acknowledgeFirstReinstall" },
  downgrade: { title: "apps.review.downgradeTitle", from: "apps.review.downgradeFrom", action: "apps.review.downgrade",
    acknowledge: "apps.review.acknowledgeFirstDowngrade" },
  unchanged: { title: "apps.review.unchangedTitle", from: "apps.review.unchangedFrom", action: "common:actions.close", acknowledge: "" },
};

/** The toast's line once it is installed; no change is an app that wasn't there. */
export function installedLine(change?: AppChange): string {
  return change === "reinstall" ? "apps.reinstalledToast" : change === "downgrade" ? "apps.downgradedToast"
    : change ? "apps.updatedToast" : "apps.installedToast";
}
