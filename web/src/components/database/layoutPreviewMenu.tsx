import { useMemo, useRef } from "react";
import type { SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import type { Page } from "@/lib/types";
import { PageIconGlyph } from "../page/PageIcon";
import { pageIconSource } from "./DatabaseFilterValueInput";
import styles from "./DatabasePageLayoutBuilder.module.css";

const NO_ROWS: SidebarMenuRow[] = [];

/** A page's icon on its row, its page's glyph where it has none, worked out as its row draws. */
function PreviewPageIcon({ page }: { page: Page }) {
  return <span className={styles.previewIcon} aria-hidden="true"><PageIconGlyph page={pageIconSource(page)} size={18} box={20} /></span>;
}

/**
 * The layout builder's "미리보기" list while it shows (`open`): every page to
 * preview with, found by its title, its icon before its name, the one
 * previewed checked. Made again only as the pages, the search or the one
 * previewed change, not at each draw of the builder: a database's 100,000
 * pages listed again there held the tab (its rows are drawn as the list shows
 * them, SidebarActionMenu).
 */
export function useLayoutPreviewMenuRows(open: boolean, pages: readonly Page[], query: string, previewed: string | undefined,
  choose: (pageId: string) => void): SidebarMenuRow[] {
  const chosen = useRef(choose);
  chosen.current = choose;
  return useMemo(() => {
    if (!open) return NO_ROWS;
    const found = query.trim().toLocaleLowerCase();
    return (found ? pages.filter((page) => (page.title || untitledPageDisplayTitle(page)).toLocaleLowerCase().includes(found)) : pages)
      .map((page) => ({ key: page.id, label: page.title || untitledPageDisplayTitle(page), checked: page.id === previewed,
        icon: <PreviewPageIcon page={page} />, run: () => chosen.current(page.id) }));
  }, [open, pages, previewed, query]);
}
