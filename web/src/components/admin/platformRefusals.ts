import { LeafenApiError } from "@/apiTransport";
import { displayDate } from "@/lib/displayDate";
import { logProductError } from "@/lib/safeErrorLog";
import { listed } from "@/lib/sentenceGap";
import { PlatformRefused } from "./platformAnswered";

type Translate = (key: string, values?: Record<string, unknown>) => string;

// The refusals of an app's package that Leafen has words for, by the
// platform's codes (internal/platform); another says its own line, its code
// in the log.
const SAID = new Set(["unsigned_needs_trust", "slug_taken", "installed_elsewhere", "slug_kept", "signer_changed", "app_revoked", "package_invalid",
  "catalog_package_refused", "catalog_package_changed", "not_administrator", "release_changed", "data_ahead", "step_changed", "page_plugin_release", "github_address_invalid", "github_release_not_found",
  "github_limit_reached", "github_unreachable", "github_several_packages", "github_no_package", "github_package_not_found",
  "github_package_too_large", "final_at_install", "needs_leafen", "github_release_other_app", "github_app_not_found", "github_unavailable",
  "setting_url_invalid", "credential_invalid", "take_back_first", "manager_unknown", "app_handed", "door_around_shut",
  "address_invalid", "address_name", "address_allow", "address_port_only", "address_self", "address_leafen", "address_metadata", "address_nowhere",
  "address_unfound", "address_closed", "address_too_many", "address_not_found", "address_moved_inside",
  "certificate_none", "certificate_secret", "certificate_size", "certificate_expired", "certificate_early", "certificate_names",
  "short_invalid", "short_held", "short_taken", "takeout_making", "takeout_no_data", "takeout_gone", "disk_low",
  "embed_site_invalid", "embed_sites_full"]);

/** Why the platform didn't do what was asked, in the reader's words. */
export function platformRefusalText(failure: unknown, t: Translate, line: string): string {
  if (failure instanceof PlatformRefused) {
    // A server's certificate that names no address says that, rather than which.
    if (failure.code === "certificate_names" && !failure.names.length) return t("apps.platform.refusals.certificate_nameless");
    if (SAID.has(failure.code)) {
      return t(`apps.platform.refusals.${failure.code}`, { version: failure.needs, date: failure.date && displayDate(failure.date), names: listed(failure.names) });
    }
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
