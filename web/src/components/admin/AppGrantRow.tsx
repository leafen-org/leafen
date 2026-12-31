import { useId } from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { PendingCheckbox } from "@/components/PendingCheckbox";
import type { AppGrant } from "@/appPlatformWire.generated";
import peopleStyles from "./AppGrantPeopleDialog.module.css";
import styles from "./AppGrantRow.module.css";

/**
 * How many people and groups a choice names, in the words every place that
 * says who may use a page plugin has them: an organization's settings and
 * the server's list of plugins. One left with no one — its only group was
 * deleted — says so while it is on; "" where no one was chosen yet.
 */
export function grantChosenText(t: TFunction<"serverConsole">, grant: AppGrant | undefined): string {
  const groups = grant?.groupIds?.length ?? 0;
  const people = grant?.userIds.length ?? 0;
  if (groups) {
    return t("apps.people.openGroups", { groups, count: people,
      groupsText: t("apps.people.groupsCount", { count: groups }), peopleText: t("apps.people.peopleCount", { count: people }) });
  }
  return people || grant?.on ? t("apps.people.open", { count: people }) : "";
}

/**
 * An organization's line under an app's "사용할 수 있는 사람": its everyone
 * check, then one column holding the organization's name and the link to the
 * people chosen. A name or link that wraps goes on under the name's first
 * letter, not under the check (2026-11-15: at 768 and on a phone "사람 선택"
 * dropped under the check box). Read only, for someone who may see but not
 * change it, the check stays as it is and the people chosen are words.
 */
export function AppGrantRow({ tenancyKey, tenancyName, grant, disabled, readOnly = false, onEveryone, onChoose }: {
  tenancyKey: string;
  tenancyName: string;
  grant: AppGrant | undefined;
  disabled: boolean;
  readOnly?: boolean;
  onEveryone(value: boolean): void;
  onChoose(): void;
}) {
  const { t } = useTranslation("serverConsole");
  const id = useId();
  const chosen = grantChosenText(t, grant);
  return (
    <span className={styles.grant}>
      <span className={styles.check}>
        <PendingCheckbox id={id} className={styles.checkInput} busy={disabled} disabled={readOnly} data-app-grant={tenancyKey}
          checked={Boolean(grant?.everyone)} onChange={onEveryone} />
      </span>
      <span className={styles.text}>
        <label htmlFor={id}>{t("apps.everyoneIn", { tenancy: tenancyName })}</label>
        {grant?.everyone ? null : readOnly ? (
          chosen ? <span className={styles.chosen} data-app-grant-chosen={tenancyKey}>{chosen}</span> : null
        ) : (
          <button type="button" className={peopleStyles.peopleButton} disabled={disabled} data-app-grant-people-open={tenancyKey} onClick={onChoose}>
            {chosen || t("apps.people.choose")}
          </button>
        )}
      </span>
    </span>
  );
}
