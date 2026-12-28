import { useEffect, useRef, useState } from "react";
import type { DatabaseToolbarTaskFeatureWire } from "@/databaseToolbarConfigWire.generated";
import type { GraphProperty } from "@/contentGraph";
import type { createDatabaseToolbarConfigService } from "@/lib/databaseToolbarConfigService";
import { onTemplateDraftSent } from "@/lib/templateDraftSend";
import { aborted, useSettingsReadUnanswered, useSettingsWriteUnanswered } from "./useSettingsWriteUnanswered";
import { errorField } from "@/lib/errorField";

/**
 * Reads a database's toolbar settings for its toolbar (NativeDatabaseToolbarMount),
 * for whoever is signed in and sees it: what its views show — which rows are sub-items,
 * which status is done — reads the same to someone who may only read it, on a locked
 * page too. They are read again as a template's editor sends its draft or the
 * dependency or sub-item pair leaves. A read the server didn't answer goes again when it may answer, the first
 * one too (a database opened while the server was away); a change it didn't answer is
 * said and read again once it answers (useSettingsWriteUnanswered). Gives that check
 * for the changes, and whether the settings wait for a server that is away (`away`),
 * what this device kept of them shown meanwhile.
 */
export function useToolbarSettingsRead({
  service, pageId, dataSourceId, readOnly, trashed, configurationReady, features, properties, onReset, onError,
}: {
  service: ReturnType<typeof createDatabaseToolbarConfigService> | null;
  pageId: string;
  dataSourceId: string;
  readOnly: boolean;
  /** The database is in the trash, where its settings aren't told: read once it is back. */
  trashed: boolean;
  configurationReady: boolean;
  features: DatabaseToolbarTaskFeatureWire | null | undefined;
  properties: readonly GraphProperty[];
  /** Leaves the settings read for another database, or for one not made yet. */
  onReset(): void;
  onError(error: unknown): void;
}) {
  const latest = useRef({ readOnly, onReset, onError });
  latest.current = { readOnly, onReset, onError };
  // Whose settings were read, "" until a read of them is answered or under way.
  const readFor = useRef("");
  const [readTurn, setReadTurn] = useState(0), [away, setAway] = useState(false);
  const readUnanswered = useSettingsReadUnanswered(() => {
    if (readFor.current) void service?.refresh(pageId, dataSourceId).catch(readUnanswered);
    else setReadTurn((turn) => turn + 1);
  });
  const unanswered = useSettingsWriteUnanswered(() => void service?.refresh(pageId, dataSourceId).catch(readUnanswered));
  useEffect(() => service && !readOnly ? onTemplateDraftSent(dataSourceId, () => void service.refresh(pageId, dataSourceId).catch(readUnanswered))
    : undefined, [dataSourceId, pageId, readOnly, readUnanswered, service]);

  useEffect(() => {
    const key = `${pageId}\u0000${dataSourceId}`;
    if (readFor.current !== key || !configurationReady) {
      readFor.current = "";
      setAway(false);
      service?.dispose();
      latest.current.onReset();
    }
    if (!service || !configurationReady || trashed || readFor.current === key) return;
    readFor.current = key;
    let current = true;
    // Settings no longer there are a database gone from the page (a wiki
    // turned back into a page): its view leaves with the page's next read,
    // and nothing failed to save.
    // Who may only read the database did nothing that failed either.
    // Read again once the server answers, what is shown of them stays till then.
    void service.refresh(pageId, dataSourceId).then(() => setAway(false), (error) => {
      const said = !current || errorField(error, "status") === 404 || aborted(error);
      if (!said && readUnanswered(error)) {
        setAway(true);
        return;
      }
      if (readFor.current === key) readFor.current = "";
      if (!said && !latest.current.readOnly) latest.current.onError(error);
    });
    return () => { current = false; };
  }, [configurationReady, dataSourceId, pageId, readTurn, readUnanswered, service, trashed]);

  // Deleting a property of the dependency pair or of the sub-item pair turns
  // them off on the server: once the pair is gone from the database, the
  // settings are read again.
  const pairGone = (feature: Record<string, unknown> | null | undefined, ids: readonly string[]) => feature?.enabled === true
    && ids.some((key) => typeof feature[key] === "string" && !properties.some((property) => property.id === feature[key]));
  const featurePairGone = pairGone(features?.dependencies, ["predecessorPropertyId", "successorPropertyId"])
    || pairGone(features?.subitems, ["parentPropertyId", "subitemsPropertyId"]);
  useEffect(() => {
    if (featurePairGone && service) void service.refresh(pageId, dataSourceId).catch(readUnanswered);
  }, [dataSourceId, featurePairGone, pageId, readUnanswered, service]);
  return { unanswered, away };
}
