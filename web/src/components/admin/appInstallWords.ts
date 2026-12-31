import type { AppInstalledRef } from "@/appPlatformWire.generated";
import type { PlatformSource } from "./platformAppsApi";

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

/** Where a version on the app platform came from; "" for one of a list, which its review tells, and one kept before the platform said. */
export function platformSourceText(source: PlatformSource | undefined, t: (key: string, values?: Record<string, unknown>) => string): string {
  if (source?.kind === "github") return t("serverConsole:apps.platform.fromGitHub", { repo: source.repo ?? "" });
  if (source?.kind === "file") return t("serverConsole:apps.platform.fromFile");
  if (source?.kind !== "link") return "";
  return source.host ? t("serverConsole:apps.platform.fromLinkOf", { host: source.host }) : t("serverConsole:apps.platform.fromShareFile");
}

/** The toast's line once it is installed; no change is an app that wasn't there. */
export function installedLine(change?: AppChange): string {
  return change === "reinstall" ? "apps.reinstalledToast" : change === "downgrade" ? "apps.downgradedToast"
    : change ? "apps.updatedToast" : "apps.installedToast";
}
