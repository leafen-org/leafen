import { LeafenApiError } from "@/apiTransport";
import { logProductError } from "@/lib/safeErrorLog";
import { PlatformRefused } from "./platformAppsApi";

type Translate = (key: string, values?: Record<string, unknown>) => string;

// The refusals of an app's package that Leafen has words for, by the
// platform's codes (internal/platform); another says its own line, its code
// in the log.
const SAID = new Set(["unsigned_needs_trust", "slug_taken", "installed_elsewhere", "slug_kept", "signer_changed", "app_revoked", "package_invalid",
  "catalog_package_refused", "not_administrator", "release_changed", "data_ahead", "page_plugin_release", "github_address_invalid", "github_release_not_found",
  "github_limit_reached", "github_unreachable", "github_several_packages", "github_no_package", "github_package_not_found",
  "github_package_too_large", "github_release_other_app", "github_app_not_found", "github_unavailable"]);

/** Why the platform didn't do what was asked, in the reader's words. */
export function platformRefusalText(failure: unknown, t: Translate, line: string): string {
  if (failure instanceof PlatformRefused) {
    if (SAID.has(failure.code)) return t(`apps.platform.refusals.${failure.code}`);
    logProductError("warn", "settings.unlocalized-backend-error", failure, { errorCode: failure.code });
  }
  return line;
}

/**
 * Why a page plugin's package wasn't brought from its GitHub release, "" for
 * another refusal: the same reasons as an app's, whose codes are the same
 * after Leafen's prefix (internal/app/app_platform_github.go).
 */
export function gitHubRefusalText(failure: unknown, t: Translate): string {
  const code = failure instanceof LeafenApiError ? (failure.code ?? "").replace(/^LEAFEN_APP_/u, "").toLowerCase() : "";
  return code.startsWith("github_") && SAID.has(code) ? t(`apps.platform.refusals.${code}`) : "";
}
