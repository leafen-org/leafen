import { useTranslation } from "react-i18next";
import type { GraphProperty } from "@/contentGraph";
import { EyeSlashIcon, LockIcon, SecurityKeyIcon } from "@/icons/leafen";
import { propertyGivesAccess } from "@/lib/propertyAccess";
import { joinSentences } from "@/lib/sentenceGap";
import styles from "./PropertyAccessMarks.module.css";

/** The lock a restricted property's name shows, to everyone. */
export function PropertyAccessLock() {
  const { t } = useTranslation("tableView");
  return (
    <span className={styles.lock} role="img" aria-label={t("propertyAccessRestricted")} data-property-access-lock>
      <LockIcon size="tiny" aria-hidden="true" />
    </span>
  );
}

/**
 * The key a property's name shows while a page rule goes by it: whoever it
 * names in a row has that row's page by it, so filling it in gives access.
 * The name's tip and description say what (usePropertyGivesAccessWords).
 */
export function PropertyAccessKey({ property, place }: { property: Pick<GraphProperty, "type" | "givesAccess">; place: "head" | "row" | "pinned" }) {
  const gives = propertyGivesAccess(property);
  return gives ? <span className={styles.key} data-place={place} data-property-access-key={gives} aria-hidden="true"><SecurityKeyIcon pixels={14} /></span> : null;
}

/** Who has what by a property a page rule goes by, and that someone it names doesn't yet; empty for any other. */
export function usePropertyGivesAccessWords(property: Pick<GraphProperty, "name" | "type" | "givesAccess" | "givesAccessWaits">) {
  const { t } = useTranslation("tableView");
  const gives = propertyGivesAccess(property);
  return gives ? joinSentences([t(`propertyGivesAccess.${gives}`, { property: property.name }),
    ...(property.givesAccessWaits ? [t("propertyGivesAccess.waits")] : [])]) : "";
}

/** Those words in the name's tip, a key before them. */
export function PropertyGivesAccessLine({ words }: { words: string }) {
  return words ? <span className={styles.keyLine} data-property-gives-access-tip=""><SecurityKeyIcon pixels={14} aria-hidden="true" /><span>{words}</span></span> : null;
}

/** A value the reader may not see: "사용 권한 없음" beside a struck eye. */
export function PropertyNoAccessValue() {
  const { t } = useTranslation("tableView");
  return (
    <span className={styles.noAccess} data-property-no-access>
      <EyeSlashIcon size="small" aria-hidden="true" />{t("propertyNoAccess")}
    </span>
  );
}
