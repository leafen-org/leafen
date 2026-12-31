import { useTranslation } from "react-i18next";
import { RoundCloseIcon } from "@/icons/leafen";
import { ArrowLeft } from "../icons";
import styles from "./RelationPropertyCreationDialog.module.css";

/**
 * A new relation's head: its screen's name and "×". Listing the databases
 * again from "새 관계형" it has a "←" before the name, back to "새 관계형"
 * with the database chosen; opened from the view settings' "새 속성", both of
 * its screens have one, back to that screen's types.
 */
export function RelationCreationHead({ title, busy, onBack, onCancel }: {
  title: string;
  busy: boolean;
  onBack?: () => void;
  onCancel: (byKeys: boolean) => void;
}) {
  const { t } = useTranslation(["propertyTypeConfig", "common"]);
  return (
    <div className={styles.relationCreateHeader} data-back={onBack ? "true" : undefined}>
      {onBack ? (
        <button type="button" className={styles.relationCreateBack} aria-label={t("common:actions.back")} disabled={busy} onClick={onBack}>
          <ArrowLeft size="small" aria-hidden="true" />
        </button>
      ) : null}
      <strong>{title}</strong>
      <button type="button" className={styles.relationCreateClose} aria-label={t("propertyTypeConfig:cancelRelationCreation")}
        disabled={busy} onClick={(event) => onCancel(event.detail === 0)}>
        <RoundCloseIcon size="tiny" aria-hidden="true" />
      </button>
    </div>
  );
}
