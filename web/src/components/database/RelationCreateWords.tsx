import type { HTMLAttributes } from "react";
import { useTranslation } from "react-i18next";
import { usePageNames } from "@/lib/pageNames";
import type { Page } from "@/lib/types";
import { wordsInParts } from "@/lib/wordsInParts";
import { PageIconGlyph } from "../page/PageIcon";
import styles from "./databaseSheet";

/**
 * "⛁ T에 새 〈words〉 페이지 생성": the page a search names, made in the related database
 * — the relation picker's and a relation group's "+ 신규 그룹" say it alike, and a
 * phone's relation filter, its ⛁ 24 and the name 2 after it (`phone`).
 */
export function RelationCreateWords({ title, database, labelProps, phone }: { title: string; database?: Page; labelProps?: HTMLAttributes<HTMLElement>; phone?: boolean }) {
  const { t } = useTranslation("propertyCell");
  // The words to be are the name's own part, not the translation's: a title may hold anything.
  const parts = wordsInParts(t("propertyCell:newRelationParts", { title: "" }));
  return <span {...labelProps} className={styles.relationCreateText}>
    {parts.map(({ tag, text, spaced }, index) => {
      if (tag === "name") return <span key={index} className={styles.relationCreateName}>{title}</span>;
      if (tag === "db") return <RelationCreateDatabase key={index} page={database} phone={phone} />;
      // The name's own 4 parts what comes after it.
      const gap = spaced && index > 0 && parts[index - 1].tag !== "name";
      return <span key={index} className={tag === "m" ? styles.relationCreateQuiet : undefined} data-spaced={gap || undefined}>{text}</span>;
    })}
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
