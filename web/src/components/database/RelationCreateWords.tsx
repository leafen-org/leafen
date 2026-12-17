import type { HTMLAttributes } from "react";
import { Trans, useTranslation } from "react-i18next";
import { usePageNames } from "@/lib/pageNames";
import type { Page } from "@/lib/types";
import { PageIconGlyph } from "../page/PageIcon";
import styles from "./databaseSheet";

/**
 * "⛁ T에 새 〈words〉 페이지 생성": the page a search names, made in the related database
 * — the relation picker's and a relation group's "+ 신규 그룹" say it alike, and a
 * phone's relation filter, its ⛁ 24 and the name 2 after it (`phone`).
 */
export function RelationCreateWords({ title, database, labelProps, phone }: { title: string; database?: Page; labelProps?: HTMLAttributes<HTMLElement>; phone?: boolean }) {
  const { t } = useTranslation("propertyCell");
  return <span {...labelProps} className={styles.relationCreateText}>
    <Trans t={t} i18nKey="propertyCell:newRelationParts" values={{ title }} components={{
      m: <span className={styles.relationCreateQuiet} />, name: <span className={styles.relationCreateName} />,
      db: <RelationCreateDatabase page={database} phone={phone} /> }} />
  </span>;
}

/** The related database a new page goes in, as its search names it: its icon and name. */
function RelationCreateDatabase({ page, phone }: { page?: Page; phone?: boolean }) {
  const pageNames = usePageNames();
  if (!page) return null;
  return <span className={styles.relationCreateDatabase} data-phone={phone ? "true" : undefined}>
    <span className={styles.relationScopeIcon}><PageIconGlyph page={{ icon: page.icon ?? "", iconType: page.iconType, kind: "database" }}
      size={phone ? 21.6 : 18} database="cylinder" /></span>
    <span>{pageNames.database(page)}</span>
  </span>;
}
