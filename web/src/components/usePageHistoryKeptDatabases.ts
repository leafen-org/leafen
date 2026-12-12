import { useEffect, useMemo, useState } from "react";
import type { PageHistoryService } from "@/lib/pageHistoryService";
import type { PageHistoryDatabase } from "@/pageHistoryWire.generated";
import { pageHistoryRelationRows, type HistoryRelationRows, type HistoryRelationRowsRead } from "./pageHistoryRelationRows";

type KeptDatabases = { versionId: string; databases: PageHistoryDatabase[]; relationRows: HistoryRelationRows };

/**
 * The page's databases as they are now, which a restore keeping them shows
 * in place of the version's,
 * with the rows their relations name now: the restore preview draws a
 * kept database's relation cells, and the rollups over them, as they read
 * now. The relation rows — their names and icons — are the
 * server's for this reader, now, as the version's are; the preview reads both.
 */
export function usePageHistoryKeptDatabases(
  service: PageHistoryService, currentVersionId: string, keeps: boolean,
  version: HistoryRelationRowsRead | null | undefined,
) {
  const [current, setCurrent] = useState<KeptDatabases | null>(null);
  useEffect(() => {
    if (!keeps || !currentVersionId || current?.versionId === currentVersionId) return;
    let live = true;
    service.readCurrentSnapshot(currentVersionId).then((result) => {
      if (live && result) {
        setCurrent({ versionId: currentVersionId, databases: result.databases ?? [], relationRows: pageHistoryRelationRows(result) });
      }
    }).catch(() => {
      // Without them, the restore shows the version's own.
    });
    return () => { live = false; };
  }, [current?.versionId, currentVersionId, keeps, service]);
  const kept = keeps && current?.versionId === currentVersionId ? current : null;
  const versionRows = pageHistoryRelationRows(version);
  const relationRows = useMemo((): HistoryRelationRows | undefined => (kept ? {
    titles: { ...versionRows.titles, ...kept.relationRows.titles },
    icons: { ...versionRows.icons, ...kept.relationRows.icons },
  } : undefined), [kept, versionRows]);
  return kept && relationRows ? { databases: kept.databases, relationRows } : null;
}
