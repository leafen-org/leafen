import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { api } from "@/api";
import { X } from "@/icons/leafen";
import { personValue, storePersonValue } from "@/lib/browserStorage";
import { followAcrossTabs } from "@/lib/followAcrossTabs";
import { IMPORTED_PEOPLE_PART } from "@/lib/importedPeopleMappingView";
import { peopleRuleWaitsTopic, tellPeopleRuleWaits, type PeopleRuleWaitCounts } from "@/lib/peopleRuleWaits";
import { afterStart } from "@/lib/startSettled";
import type { Session, Workspace } from "@/types";
import styles from "../admin/BackupFailureNotice.module.css";
import { BandControls, BandWords } from "../admin/BandWords";
import { requestSettingsWindow } from "../settings/settingsWindowRequest";

const CHECK_EVERY_MS = 30 * 60_000;
const DISMISSED = "leafen:people-rule-waits-dismissed";
const PUT_BACK_DISMISSED = "leafen:rules-put-back-dismissed";
const LEFT_DISMISSED = "leafen:left-people-pages-dismissed";
const MOVED_DISMISSED = "leafen:moved-people-pages-dismissed";
const ROWS_DISMISSED = "leafen:moved-rows-pages-dismissed";

/**
 * The band over the app for a workspace's owner while a database of it waits
 * for them (ImportedPeopleWaits), by names to correct or by rules an update put back, or once an update found pages open to
 * people who left, a move left pages closed to people or rows went to another database still open (LeftPeoplePages): it
 * opens the setting where they choose, and dismissed it stays away on this browser; the setting keeps asking.
 */
export function usePeopleRuleWaitsNotice(session: Session, workspace: Pick<Workspace, "id" | "name" | "role" | "guest"> | null): ReactNode {
  const { t } = useTranslation(["importedPeopleMapping", "common"]);
  const workspaceId = workspace && !workspace.guest && workspace.role !== "member" ? workspace.id : "";
  const [found, setFound] = useState<PeopleRuleWaitCounts & { workspaceId: string } | null>(null);
  const [dismissed, setDismissed] = useState("");
  useEffect(() => {
    if (!workspaceId) return undefined;
    const controller = new AbortController();
    let stop = () => {};
    afterStart(() => {
      if (controller.signal.aborted) return;
      stop = followAcrossTabs(peopleRuleWaitsTopic(workspaceId), CHECK_EVERY_MS,
        () => api.peopleRuleWaits(session, workspaceId, { brief: true, signal: controller.signal })
          .then((counts) => tellPeopleRuleWaits(workspaceId, counts)),
        (counts) => { if (counts && typeof counts === "object") setFound({ ...counts as PeopleRuleWaitCounts, workspaceId }); }, { now: true });
    });
    return () => { controller.abort(); stop(); };
  }, [session, workspaceId]);
  if (!workspaceId || found?.workspaceId !== workspaceId) return null;
  // What waits comes first; the band of the other is there once it is chosen or dismissed.
  const band = ([[DISMISSED, found.waiting - found.putBackWaiting, "waitsBand"], [PUT_BACK_DISMISSED, found.putBackWaiting, "putBackBand"],
    [LEFT_DISMISSED, found.leftWaiting - found.movedWaiting - found.rowsWaiting, "leftBand"],
    [MOVED_DISMISSED, found.movedWaiting, "movedBand"], [ROWS_DISMISSED, found.rowsWaiting, "rowsBand"]] as const)
    .map(([kept, count, words]) => ({ key: `${kept}:${workspaceId}`, count, words }))
    .find(({ key, count }) => count > 0 && dismissed !== key && !personValue(key, { userId: session.user.id }));
  if (!band) return null;
  return (
    <div className={styles.suggestion} role="status" data-people-rule-waits-notice>
      <BandWords text={t(`importedPeopleMapping:${band.words}`, { workspace: workspace?.name ?? "" })} />
      <BandControls>
        <button type="button" className={styles.suggestionAction}
          onClick={() => requestSettingsWindow({ section: "people", part: IMPORTED_PEOPLE_PART })}>{t("importedPeopleMapping:waitsBandOpen")}</button>
        <button type="button" className={styles.dismiss} aria-label={t("common:actions.close")} title={t("common:actions.close")}
          onClick={() => { storePersonValue(band.key, "1", { userId: session.user.id }); setDismissed(band.key); }}>
          <X size="regular" aria-hidden="true" />
        </button>
      </BandControls>
    </div>
  );
}
