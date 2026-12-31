import { useState } from "react";
import { useTranslation } from "react-i18next";

import { PersonAvatar } from "@/components/people/PersonAvatar";
import { importedPeopleFailureMessage, type ImportedPeopleMappingService } from "@/lib/importedPeopleMappingView";
import { pageHref } from "@/lib/navigation";
import { tellPeopleRuleWaits, type PeopleRuleOpening, type PeopleRuleWaits } from "@/lib/peopleRuleWaits";
import { joinSentences } from "@/lib/sentenceGap";

import chromeStyles from "./WorkspaceSettingsChrome.module.css";
import memberStyles from "./WorkspaceSettingsMembers.module.css";
import responsiveStyles from "./WorkspaceSettingsResponsive.module.css";
import styles from "./ImportedPeopleWaits.module.css";

/** What naming someone opens there, in the same words wherever it is said (people_rule_openings.go). */
export function PeopleRuleOpeningWords({ opening }: { opening: PeopleRuleOpening }) {
  const { t } = useTranslation(["importedPeopleMapping", "common"]);
  const title = opening.databaseTitle || (opening.pageId ? t("common:labels.untitled") : t("importedPeopleMapping:opensHiddenDatabase"));
  return <>{joinSentences([
    ...(opening.pages > 0 ? [t("importedPeopleMapping:opensPages", { count: opening.pages, title })] : []),
    ...(opening.writers > 0 ? [t("importedPeopleMapping:opensWriters", { count: opening.writers, title })] : []),
    ...(opening.copies ? [t("importedPeopleMapping:opensCopies", { title })] : []),
  ])}</>;
}

/**
 * Databases that wait for the workspace's owner: naming someone there as who
 * they are opens pages to them by the database's page rules, which an update
 * doesn't do by itself. The owner sees whom and how many pages, and names
 * them or leaves the database as it is, which can be chosen again later.
 *
 * Those over rules an update put back on a moved database (`putBack`) stand
 * by themselves: whom they are over is named there right already, so the same
 * choice opens the pages alone.
 */
export function ImportedPeopleWaits({ onChange, part, putBack = false, service, waits, workspaceId }: {
  onChange: (waits: PeopleRuleWaits) => void;
  /** The settings part this section answers for, when no other does. */
  part?: string;
  putBack?: boolean;
  service: ImportedPeopleMappingService;
  waits: readonly PeopleRuleOpening[];
  workspaceId: string;
}) {
  const { t } = useTranslation(["importedPeopleMapping", "common"]);
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

  const take = (next: PeopleRuleWaits) => {
    onChange(next);
    tellPeopleRuleWaits(workspaceId, next);
  };
  const choose = async (wait: PeopleRuleOpening, open: boolean) => {
    setBusy(`${wait.dataSourceId}\u0000${wait.userId}`);
    setNotice("");
    setError("");
    try {
      take(await service.chooseWait(workspaceId, wait, open));
      const name = wait.name || wait.email;
      if (open) setNotice(putBack ? t("importedPeopleMapping:leftOpened", { count: wait.pages, name }) : t("importedPeopleMapping:waitOpened", { name }));
    } catch (caught) {
      // More or fewer pages would open than the owner was shown: they see the counts now and choose again.
      const changed = caught instanceof Error && "status" in caught && caught.status === 409;
      setError(changed ? t("importedPeopleMapping:waitChanged") : importedPeopleFailureMessage(caught, "apply"));
      if (changed) await service.listWaits(workspaceId).then(take, () => undefined);
    } finally {
      setBusy("");
    }
  };

  if (!waits.length && !notice && !error) return null;
  return (
    <div className={putBack ? responsiveStyles.subsection : undefined} data-people-rule-waits={putBack ? "put-back" : ""} data-settings-part={part}>
      {putBack ? <div className={chromeStyles.sectionHeader}>
        <div>
          <div className={responsiveStyles.subsectionTitle}>{t("importedPeopleMapping:putBackTitle")}</div>
          <div className={chromeStyles.organizationMeta}>{t("importedPeopleMapping:putBackBody")}</div>
        </div>
      </div> : waits.length ? <div className={chromeStyles.organizationMeta}>{t("importedPeopleMapping:waitsBody")}</div> : null}
      {error ? <div className={chromeStyles.notice} role="alert">{error}</div> : null}
      {notice ? <div className={chromeStyles.notice} data-tone="neutral" role="status">{notice}</div> : null}
      <div className={memberStyles.memberList}>
        {waits.map((wait) => {
          const name = wait.name || wait.email;
          const key = `${wait.dataSourceId}\u0000${wait.userId}`;
          return (
            <div key={key} className={memberStyles.memberRow}>
              <PersonAvatar className={memberStyles.memberAvatar} name={name} avatar={wait.avatar} size={34} />
              <span className={memberStyles.memberText}>
                <strong>{name}</strong>
                <span className={styles.words}>
                  <PeopleRuleOpeningWords opening={wait} />
                  {wait.pageId ? <>{" · "}<a href={pageHref(wait.pageId)}>{t("importedPeopleMapping:waitDatabase")}</a></> : null}
                  {wait.kept ? <>{" · "}{t("importedPeopleMapping:waitKept")}</> : null}
                </span>
              </span>
              <span className={memberStyles.memberControls}>
                {wait.kept ? null : <button type="button" className={chromeStyles.secondaryButton} disabled={Boolean(busy)}
                  onClick={() => void choose(wait, false)}>{t("importedPeopleMapping:waitKeep")}</button>}
                <button type="button" className={wait.kept ? chromeStyles.secondaryButton : chromeStyles.primaryButton} disabled={Boolean(busy)}
                  aria-busy={busy === key || undefined}
                  aria-label={putBack ? t("importedPeopleMapping:leftOpenAria", { name }) : t("importedPeopleMapping:waitOpenAria", { name, title: wait.databaseTitle })}
                  onClick={() => void choose(wait, true)}>{t(putBack ? "importedPeopleMapping:movedOpen"
                    : busy === key ? "importedPeopleMapping:waitOpening" : "importedPeopleMapping:waitOpen")}</button>
              </span>
            </div>
          );
        })}
      </div>
    </div>
  );
}
