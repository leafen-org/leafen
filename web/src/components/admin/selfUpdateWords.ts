import type { AppCatalogEntry } from "@/appPlatformWire.generated";

// The codes the server says beside a newer version (internal/appupdate), each with a sentence of its own.
const SAID = new Set(["comes", "needs_leafen", "went_back", "asks_more", "other_key", "page_data", "others_use", "unusable", "failed", "unread"]);

/**
 * Whether a newer version of an installed app installs itself soon, or why
 * it waits for the administrator: a line beside it, in the words of
 * `serverConsole`. "" where there is nothing to say: apps don't update
 * themselves on this server, or this one never does.
 */
export function selfUpdateText(entry: Pick<AppCatalogEntry, "selfUpdate">, t: (key: string) => string): string {
  const code = entry.selfUpdate ?? "";
  return SAID.has(code) ? t(`apps.selfUpdate.${code}`) : "";
}

type Newer = NonNullable<AppCatalogEntry["newer"]>;

/**
 * An installed app's newest version, where it needs a newer Leafen than this
 * server runs: beside an older one the server is offered in its place, or
 * with none that fits.
 */
export function versionTooNew(entry: AppCatalogEntry): Newer | undefined {
  return entry.newer ?? (entry.installedChange === "update" && !entry.fits ? { version: entry.version, minLeafen: entry.minLeafen } : undefined);
}

/** The line that says so. */
export const tooNewText = (newer: Newer, t: (key: string, values: Record<string, unknown>) => string) =>
  t("serverConsole:apps.platform.updateNeedsLeafen", { version: newer.version, leafen: newer.minLeafen });

/** Why an app being installed isn't at its newest version: this server is too old for that one. */
export const fitsHereText = (version: string, newer: Newer, t: (key: string, values: Record<string, unknown>) => string) =>
  t("serverConsole:apps.fitsHere", { version, newer: newer.version, leafen: newer.minLeafen });
