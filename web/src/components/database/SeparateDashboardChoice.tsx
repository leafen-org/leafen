import { useTranslation } from "react-i18next";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { Plus } from "@/icons/leafen";
import { PhoneSheetGroup, PhoneSheetRow } from "../shell/PhoneSheet";
import { sourceGoesBeside, type DatabaseDataSourcesSurface } from "./databaseDataSourcesContext";
import styles from "./SeparateDashboardChoice.module.css";

/**
 * In place of other databases' sources, where a dashboard's widget chooses
 * its source in a database that takes none of them: a dashboard of its own,
 * empty, beside the database, which charts any database's.
 */
export function SeparateDashboardChoice({ surface, onDone }: { surface: DatabaseDataSourcesSurface; onDone(): void }) {
  const { t } = useTranslation("databaseView");
  const phone = useSidebarLayout(true).phone, goes = sourceGoesBeside(surface, "linked");
  if (!goes) return null;
  const make = () => { surface.beside?.dashboard(); onDone(); };
  if (phone) {
    return <PhoneSheetGroup>
      <PhoneSheetRow icon={<Plus size="regular" />} label={t("beside.dashboard")} description={goes.words} more={false} disabled={!goes.room}
        onPress={make} data={{ "data-separate-dashboard": "" }} />
    </PhoneSheetGroup>;
  }
  return <div className={styles.group}>
    <button type="button" className={styles.choice} disabled={!goes.room} data-separate-dashboard onClick={make}>
      <Plus size="regular" aria-hidden="true" /><span className={styles.text}><span>{t("beside.dashboard")}</span><small>{goes.words}</small></span>
    </button>
  </div>;
}
