import { Trans, useTranslation } from "react-i18next";
import { useDatabaseOwnPage } from "./databaseFullPageLink";
import styles from "./ViewPropertyMissing.module.css";

/**
 * A view with no property to lay its pages out by — a calendar or timeline
 * none of dates, a board none to group by: "날짜 속성 없음" over one centred
 * sentence whose "날짜 속성을 추가" adds one; without the right to change the
 * database, or in a version of it, the sentence only says the view needs one.
 */
export function ViewPropertyMissing({ view, onAdd }: {
  view: "calendarView" | "timelineView" | "boardView";
  /**
   * A calendar's or timeline's adds a date property and places the view by it. A board's opens the view settings'
   * properties, as one of several kinds groups it. None where the database can't change.
   */
  onAdd?: () => void;
}) {
  const { t } = useTranslation(view), ownPage = useDatabaseOwnPage();
  return (
    <div className={styles.root} data-own-page={ownPage ? "true" : undefined} data-date-view-missing={view === "boardView" ? undefined : view} data-view-property-missing={view}>
      <div className={styles.title}>{t(`${view}:empty.title`)}</div>
      <div className={styles.description}>
        {onAdd ? (
          <Trans t={t} i18nKey={`${view}:empty.add`}
            components={{ add: <button type="button" className={styles.add} onClick={onAdd} /> }} />
        ) : t(`${view}:empty.description`)}
      </div>
    </div>
  );
}
