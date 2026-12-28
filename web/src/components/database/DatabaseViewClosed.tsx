import { useTranslation } from "react-i18next";
import { EyeSlashIcon } from "@/icons/leafen";
import styles from "@/components/editor/LinkedSourceNoAccess.module.css";

/**
 * A view that filters, sorts or groups by a property that shows its reader nothing (usesClosedProperty), in its rows'
 * place under its tabs and bar, as a linked view without its source says it (LinkedSourceNoAccess): what it names isn't
 * told, only whom to ask — a published page's visitor has no one to ask as — and the way on: another view, or one to add.
 */
export function DatabaseViewClosed({ visitor, way }: { visitor: boolean; way?: "another" | "add" }) {
  const { t } = useTranslation("databaseView");
  const lines = [visitor ? "" : t("viewClosedBody"), way ? t(way === "another" ? "viewClosedOpenAnother" : "viewClosedAddOne") : ""].filter(Boolean);
  return (
    <div className={styles.box} data-database-view-closed="">
      <EyeSlashIcon size="wide" weight="regular" className={styles.icon} aria-hidden="true" />
      <div className={styles.words}>
        <div className={styles.title}>{t("viewClosed")}</div>
        {lines.map((line) => <div key={line} className={styles.body}>{line}</div>)}
      </div>
    </div>
  );
}
