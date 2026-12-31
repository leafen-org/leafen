import { createContext, type MouseEvent, useContext } from "react";
import { useTranslation } from "react-i18next";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import { openPagePeek } from "@/lib/pagePeek";
import { usePageLinkHref, usePagesOpen } from "@/lib/publicPageLinks";
import { usePublicPageOpener } from "@/lib/publicRowPeek";
import { usePageNames } from "@/lib/pageNames";
import type { Page } from "@/lib/types";
import { PageIconGlyph } from "../page/PageIcon";
import { pageIconSource } from "./PropertyRelationCellView";
import { openWholeOnTouch } from "./relatedPageOpen";
import styles from "./databaseSheet";
import { ownWords } from "@/lib/textDirection";

/** How a row's page opens a rollup's page pressed on it: in the view's peek that holds the row, beside it. */
export const RollupPageOpenContext = createContext<((pageId: string) => void) | null>(null);

/**
 * A rollup's pages shown as they are, each a link to its page, its icon and
 * underlined name pressed together. A press opens the page as the view opens
 * its own rows — at the side, or in the middle where the view says so — and,
 * from a row's page or where no view opens it, at the side, or as its own
 * page where a visitor's screen opens none beside (publicRowPeek.ts), and on
 * a touch screen always as its own page, as a relation's (openWholeOnTouch);
 * ⌘, Ctrl or ⇧ leaves it to the browser.
 */
export function RollupPageLinks({ pages, readonly, asText, onOpenPage }: {
  pages: readonly Page[];
  /** Whether it stands in a value of its own rather than an editable cell's box. */
  readonly?: boolean;
  /** Names only, where a press means something else (a relation picker's line), as at a view link (usePagesOpen). */
  asText?: boolean;
  onOpenPage?: (pageId: string) => void;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation("propValue");
  const openFromRowPage = useContext(RollupPageOpenContext), hrefOf = usePageLinkHref(), pagesOpen = usePagesOpen(), openedWhole = usePublicPageOpener();
  function open(pageId: string, event: MouseEvent<HTMLAnchorElement>) {
    // Not the card's, the row's or the cell's press under it.
    event.stopPropagation();
    if (event.metaKey || event.ctrlKey || event.shiftKey) return;
    event.preventDefault();
    if (openWholeOnTouch(hrefOf(pageId))) return;
    const opener = onOpenPage ?? openFromRowPage;
    if (opener) opener(pageId);
    else if (!openedWhole(pageId)) openPagePeek(pageId);
  }
  return (
    <span className={styles.relationChips} data-readonly={readonly ? "true" : undefined} data-rollup-pages>
      {pages.map((page, index) => {
        const named = <>
          <span className={styles.relationPageIcon} aria-hidden="true"><PageIconGlyph page={pageIconSource(page)} size={18} /></span>
          <span className={styles.relationChipText}><span className={styles.relationChipName} {...ownWords()}><PageTitleText page={page} /></span></span>
        </>;
        return asText || !pagesOpen ? <span key={`${page.id}:${index}`} className={styles.relationChip}>{named}</span> : (
          <a key={`${page.id}:${index}`} className={styles.relationChip} href={hrefOf(page.id)} data-rollup-page-link
            aria-label={t("propValue:openRelation", { title: pageNames.title(page) })}
            onClick={(event) => open(page.id, event)} onAuxClick={(event) => event.stopPropagation()}>{named}</a>
        );
      })}
    </span>
  );
}
