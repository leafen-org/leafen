import type { TFunction } from "i18next";
import { LeafenApiError } from "@/apiTransport";
import { appPlatformBounds, appPlatformErrorCodes } from "@/appPlatformWire.generated";
import { formatFileSize } from "@/components/database/files";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { gitHubRefusalText } from "./platformRefusals";

/**
 * Why an app's package wasn't taken, read from a file, a catalog or a GitHub
 * release, or installed, to the administrator; `otherwise` where Leafen has no more to
 * say. A worker's module larger than Leafen runs is its maker's to change,
 * and names the size. A file Leafen refused says so and where its problems
 * are listed — `leafen app validate` in its folder, the checks Leafen ran
 * (2026-10-16: it said only that the file couldn't be read).
 */
export function appPackageRefusal(failure: unknown, t: TFunction, otherwise: string, from?: "file"): string {
  const code = failure instanceof LeafenApiError ? failure.code : "";
  if (code === appPlatformErrorCodes.workerModuleTooLarge) {
    return t("apps.workerModuleTooLarge", { limit: formatFileSize(appPlatformBounds.workerModuleMaxBytes) });
  }
  if (from === "file") {
    if (code === appPlatformErrorCodes.unsignedRefused) return t("apps.unsignedRefused");
    if (code === appPlatformErrorCodes.packageTooLarge) return t("apps.packageTooLarge");
    if (code === appPlatformErrorCodes.manifestInvalid || code === appPlatformErrorCodes.packageInvalid) return t("apps.uploadRefused");
  }
  return gitHubRefusalText(failure, t) || settingsErrorMessage(failure, otherwise);
}
