import type { BundleSource } from "../../bundleSourcesApi";
import type { NativeNotionMigration } from "../../notionImportWire.generated";

/** The source a bundle carries on, of those its tool's bundles made in the workspace before. */
export function sourceCarriedOn(sources: readonly BundleSource[], origin: string, sameOrigin: (recorded: string, origin: string) => boolean): BundleSource | null {
  return sources.find((item) => item.origin !== undefined && sameOrigin(item.origin, origin)) ?? null;
}

/**
 * The move such a source ran, which the bundle runs again. One left before its
 * plan was agreed — its window closed at the draft — has no plan to run again:
 * the bundle starts its draft as a first move does (2026-12-09: it ran a plan
 * never saved, refused, and stopped).
 */
export function moveCarriedOn(migrations: readonly NativeNotionMigration[], connectionId: string): NativeNotionMigration | null {
  return migrations.find((item) => item.connectionId === connectionId && item.runState !== "") ?? null;
}
