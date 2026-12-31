import { useTranslation } from "react-i18next";
import type { NativeNotionMigrationRunReport } from "../../notionImportWire.generated";
import { blockAnchor } from "@/lib/blockAddress";
import { countText } from "@/lib/i18n";
import { pageHref } from "@/lib/navigation";
import { ownWords } from "@/lib/textDirection";
import styles from "./ImportLeftOutKinds.module.css";

/**
 * What was changed here that a run again wrote over with the source's own
 * change: counted apart from the rest it changed, and unfolded, each place
 * with what it says now and what it said before, as the report has them
 * (notion_migration_overwritten.go).
 */
export function MigrationOverwritten({ report }: { report: NativeNotionMigrationRunReport }) {
  const { t } = useTranslation(["importDialog", "common"]);
  const { overwritten } = report;
  if (!overwritten?.count) return null;
  const rest = overwritten.count - overwritten.places.length;
  const said = (words: string) => <span {...ownWords()}>{words}</span>;
  return (
    <div className={styles.kinds} data-migration-overwritten={overwritten.count}>
      <p className={styles.line}>{t("importDialog:migration.overwritten", { count: overwritten.count, shown: countText(overwritten.count) })}</p>
      <ul className={styles.places}>
        {overwritten.places.map((place, index) => (
          <li key={index}>
            <a className={styles.page} href={pageHref(place.pageId) + blockAnchor(place.pageId, place.blockId)} {...ownWords()}>
              {place.title.trim() || t("common:labels.untitled")}
            </a>
            {place.column ? <> · {said(place.column)}</> : null}
            {place.words ? <> — {said(place.words)}</> : null}
            {/* A block that says nothing either way, as a table's look, had no words to write over. */}
            {place.was || place.words || place.column ? (
              <span className={styles.was}>
                {t("importDialog:migration.overwrittenWas")} {place.was ? said(place.was) : t("importDialog:migration.overwrittenWasEmpty")}
              </span>
            ) : null}
          </li>
        ))}
        {rest > 0 ? <li>{t("importDialog:migration.overwrittenMore", { count: rest, shown: countText(rest) })}</li> : null}
      </ul>
    </div>
  );
}
