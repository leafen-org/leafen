import type { AppCatalogBrowse } from "@/appPlatformWire.generated";

type Entry = AppCatalogBrowse["apps"][number];

// What an entry says beside an earlier release's: a server of one
// (lib/earlierServer.ts) lists page plugins alone, each a version it takes.
const EARLIER_ENTRY: Pick<Entry, "kind" | "minLeafen" | "fits" | "keyFingerprint" | "uses" | "agent" | "schedules" | "devices" | "screenshots"
  | "license" | "changes"> = {
  kind: "page-plugin", minLeafen: "", fits: true, keyFingerprint: "", uses: [], agent: false, schedules: 0, devices: [],
  screenshots: { mobile: [], desktop: [] }, license: "", changes: {},
};

/**
 * The trusted catalogs' answer with every entry whole, of the kind asked for
 * where one was: an earlier server's entries say nothing of what came since,
 * and it lists them whatever kind is asked.
 */
export function appCatalogsRead(answer: AppCatalogBrowse, kind?: Entry["kind"]): AppCatalogBrowse {
  if (answer.apps.every((entry: Partial<Entry>) => entry.kind !== undefined)) return answer;
  const apps = answer.apps.map((entry) => ({ ...EARLIER_ENTRY, ...entry }));
  return { ...answer, apps: kind ? apps.filter((entry) => entry.kind === kind) : apps };
}
