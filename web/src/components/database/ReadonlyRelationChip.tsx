import { type KeyboardEvent as ReactKeyboardEvent, type MouseEvent as ReactMouseEvent, type RefObject, memo } from "react";
import { useTranslation } from "react-i18next";
import { pageIconSource, usePageNames } from "@/lib/pageNames";
import type { Page } from "@/lib/types";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { mergeStyleModules } from "@/lib/styleModules";
import { TitleWithCustomEmoji } from "@/components/page/TitleWithCustomEmoji";
import { PageIconGlyph } from "../page/PageIcon";
import { UnseenPageIcon, unseenPageWords } from "../page/PageNamed";
import databaseStyles from "./database.module.css";
import sheet from "./databaseSheet";
import { ownWords } from "@/lib/textDirection";

const styles: Record<string, string> = mergeStyleModules(sheet, databaseStyles);

export type RelationChipWays = {
  click(pageId: string, event: ReactMouseEvent<HTMLAnchorElement>): void;
  line(pageId: string, event: ReactMouseEvent<HTMLElement> | ReactKeyboardEvent<HTMLElement>): void;
};

/**
 * A related page's chip, for those who only read it: drawn again for its page
 * and how it opens alone, its presses going by the value as last drawn
 * (`ways`). A row's page holding a relation of 100 pages drew all their chips
 * again each time it was drawn, as an editor's did before
 * (PropertyRelationCellView).
 */
export const ReadonlyRelationChip = memo(function ReadonlyRelationChip({ page, href, line, link, ways }: {
  page: Page; href: string; line: boolean; link: boolean; ways: RefObject<RelationChipWays>;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation("propValue");
  const title = pageNames.title(page);
  return (
    <span className={styles.relationChip} data-row-relation-chip
      {...(line ? { role: "button", tabIndex: 0, "aria-label": t("openRelation", { title }),
        onClick: (event: ReactMouseEvent<HTMLElement>) => ways.current.line(page.id, event),
        onKeyDown: (event: ReactKeyboardEvent<HTMLElement>) => {
          if (fieldEnter(event) || event.key === " ") ways.current.line(page.id, event);
        } } :
        {})}>
      <span className={styles.relationPageIcon} aria-hidden="true">
        <PageIconGlyph page={pageIconSource(page)} size={18} />
      </span>
      {link ? (
        <a
          className={styles.relationChipLink}
          href={href}
          aria-label={t("openRelation", { title })}
          onClick={(e) => ways.current.click(page.id, e)}
          onAuxClick={(e) => e.stopPropagation()}
        >
          <span className={styles.relationChipName} {...ownWords()}><TitleWithCustomEmoji text={title} named={page} workspaceId={page.workspaceId} /></span>
        </a>
      ) : (
        <span className={styles.relationChipText}><span className={styles.relationChipName} {...ownWords()}>
          <TitleWithCustomEmoji text={title} named={page} workspaceId={page.workspaceId} /></span></span>
      )}
    </span>
  );
});

/**
 * The pages a relation names out of its reader's sight, for whoever edits it
 * too: one mark for them all, where the first of them stands
 * (unseenRelationPlace), which opens nothing.
 */
export function UnseenRelationChip() {
  useTranslation("propertyCell");
  return (
    <span className={styles.relationChip} data-row-relation-chip data-row-relation-missing="no-access">
      <span className={styles.relationPageIcon} aria-hidden="true"><UnseenPageIcon box={20} /></span>
      <span className={styles.relationChipText}><span className={styles.relationChipName}>{unseenPageWords()}</span></span>
    </span>
  );
}
