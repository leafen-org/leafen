import type { KeyboardEvent, MouseEvent } from "react";
import type { DbProperty } from "@/lib/types";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { pageHref } from "@/lib/navigation";
import { pageIconSource, usePageNames } from "@/lib/pageNames";
import { PageIconGlyph } from "../page/PageIcon";
import { pageNamedTitle, UnseenPageIcon, unseenPageWords } from "../page/PageNamed";
import { PhoneSheetRowMore, phoneSheetStyles as sheetStyles } from "../shell/PhoneSheet";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { filterValueText } from "./databaseFilterValueText";
import { useFilterPagesNamed } from "./filterPickLists";
import styles from "./PhoneRulePagesValue.module.css";

/**
 * A relation rule's chosen pages in its value row, each a link to its page:
 * its icon in a 24px box, 4px before its name 500 on a 1.2 line underlined by
 * a faint line at its foot, the chips 8px apart in one line that cuts off at
 * the row's end. A press on a chip opens its page; elsewhere on the row, the
 * pages to choose ("페이지 선택"). "This page" and a sprint relation's places
 * stand as their words among them.
 */
export function PhoneRulePagesValue({ value, property, snapshot, onOptions }: {
  value: unknown;
  property: DbProperty;
  snapshot: DatabaseFilterSnapshot;
  onOptions(): void;
}) {
  const pageNames = usePageNames();
  const items = Array.isArray(value) ? value : [value], pageNamed = useFilterPagesNamed([{ property, value }], snapshot);
  const press = (event: MouseEvent<HTMLDivElement>) => {
    if (!(event.target instanceof Element && event.target.closest("a[href]"))) onOptions();
  };
  const key = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget || !(fieldEnter(event) || event.key === " ")) return;
    event.preventDefault();
    onOptions();
  };
  return (
    <div role="button" tabIndex={0} className={`${sheetStyles.row} ${styles.row}`} data-indent="true" data-filter-rule-value=""
      data-filter-rule-pages="" onClick={press} onKeyDown={key}>
      <span className={sheetStyles.rowIcon} aria-hidden="true" data-phone-sheet-part="icon" />
      <span className={`${sheetStyles.rowLabel} ${styles.chips}`}>
        {items.map((item, index) => {
          const page = typeof item === "string" ? pageNamed(item) : undefined;
          if (page === "unseen") return (
            <span key={`${index}`} className={styles.chip}>
              <span className={styles.icon} aria-hidden="true"><UnseenPageIcon box={22} /></span>
              <span className={styles.name}>{unseenPageWords()}</span>
            </span>
          );
          if (typeof page !== "object") return <span key={`${index}`} className={styles.words}>
            {filterValueText(item, property, (id) => pageNamedTitle(pageNamed(id), pageNames))}</span>;
          return (
            <a key={page.id} className={styles.chip} href={pageHref(page.id)}>
              <span className={styles.icon} aria-hidden="true"><PageIconGlyph page={pageIconSource(page)} size={22} emojiBox={20} /></span>
              <span className={styles.name}>{pageNames.title(page)}</span>
            </a>
          );
        })}
      </span>
      <PhoneSheetRowMore />
    </div>
  );
}
