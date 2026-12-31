import { createContext, type MouseEvent, useContext } from "react";
import { useTranslation } from "react-i18next";
import { openPagePeek } from "@/lib/pagePeek";
import { usePageLinkHref, usePagesOpen } from "@/lib/publicPageLinks";
import { mergeStyleModules } from "@/lib/styleModules";
import { ownWords } from "@/lib/textDirection";
import sheet from "./databaseSheet";
import nameStyles from "./GroupPageName.module.css";
import { GroupPageGlyph, type GroupPage } from "./GroupPageGlyph";

const styles: Record<string, string> = mergeStyleModules(sheet, nameStyles);

/** How a view opens the page a group is named for: as it opens its own rows. */
export const GroupPageOpenContext = createContext<((pageId: string) => void) | null>(null);

/** The page a relation's group stands for, where its reader may open it. */
export function groupPageId(group: { key: string; page?: GroupPage }) {
  return group.page && group.page !== "unseen" && group.key.startsWith("page:") ? group.key.slice("page:".length) : undefined;
}

/**
 * A relation's group named in its head — a table's, a list's, a gallery's, a
 * timeline's, a board's column or sub-group — as the relation is in a cell:
 * the page's icon and its underlined name, one link. A press opens the page
 * as the view opens its rows, in the middle or whole where the view says so;
 * ⌘, Ctrl or ⇧ leaves it to the browser. Only the head's triangle folds the
 * group. At a view link, which opens no page, the name alone (usePagesOpen).
 */
export function GroupPageName({ pageId, page, name, className }: { pageId: string; page?: GroupPage; name: string; className?: string }) {
  const { t } = useTranslation("propValue");
  const open = useContext(GroupPageOpenContext) ?? openPagePeek, hrefOf = usePageLinkHref(), pagesOpen = usePagesOpen();
  function press(event: MouseEvent<HTMLAnchorElement>) {
    event.stopPropagation();
    if (event.metaKey || event.ctrlKey || event.shiftKey) return;
    event.preventDefault();
    open(pageId);
  }
  const named = <>
    <span className={styles.groupPageIcon} aria-hidden="true"><GroupPageGlyph page={page} pixels={18} /></span>
    <span className={styles.relationChipText}><span className={styles.relationChipName} {...ownWords()}>{name}</span></span>
  </>;
  const drawn = className ? `${styles.groupPageName} ${className}` : styles.groupPageName;
  if (!pagesOpen) return <span className={drawn} data-group-page-name>{named}</span>;
  return (
    <a className={drawn} href={hrefOf(pageId)} draggable={false} data-group-page-name
      aria-label={t("propValue:openRelation", { title: name })} onClick={press} onAuxClick={(event) => event.stopPropagation()}>{named}</a>
  );
}
