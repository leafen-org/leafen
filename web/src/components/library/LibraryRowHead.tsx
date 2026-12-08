import type { ComponentProps } from "react";
import { ArchivedRowMark } from "@/components/page/ArchivedRowMark";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import { useProductPages } from "@/components/product/productPagesContext";
import { databaseHeadOf, useShownDatabaseHead } from "@/lib/renameShownAtPress";
import type { TextSpan } from "@/lib/types";
import type { Page } from "@/types";
import styles from "./LibraryView.module.css";

/**
 * A library row's page with the name and icon it shows now, and whether it
 * shows archived: a database a page's body holds, listed once opened alone,
 * by the workspace's list of them and a change made anywhere shown from its
 * press (lib/renameShownAtPress.ts) — renamed, given an icon or archived from
 * its menu here, its row changes at once, as Notion's (seen 2026-12-08); any
 * other page as the row has it, archived while it is itself.
 */
function useShownRowPage(page: Page): { page: Page; archived: boolean } {
  const listed = useProductPages()?.inlineDatabases?.find((item) => item.containerId === page.id);
  const head = useShownDatabaseHead(listed ? page.id : "", databaseHeadOf(listed ?? { ...page, title: page.title ?? "" }));
  if (!listed) return { page, archived: Boolean(page.archivedAt) };
  return { page: { ...page, title: head.title, titleSpans: head.titleSpans as TextSpan[] | undefined, icon: head.icon, iconType: head.iconType },
    archived: head.archived === true };
}

/** A library row's icon as it shows now (useShownRowPage), at half strength while archived (ArchivedRowMark). */
export function LibraryRowIcon({ page, ...glyph }: { page: Page } & Omit<ComponentProps<typeof PageIconGlyph>, "page">) {
  const shown = useShownRowPage(page);
  const icon = <PageIconGlyph page={shown.page} {...glyph} />;
  return shown.archived ? <span className={styles.archivedIcon} data-library-archived-icon>{icon}</span> : icon;
}

/** A library row's title as it shows now (useShownRowPage), faded with the archive box after it while archived (ArchivedRowMark). */
export function LibraryRowTitle({ page }: { page: Page }) {
  const shown = useShownRowPage(page);
  return (
    <>
      <span className={styles.pageTitle} data-archived={shown.archived ? "" : undefined}><PageTitleText page={shown.page} /></span>
      {shown.archived ? <ArchivedRowMark className={styles.archivedMark} place="library" /> : null}
    </>
  );
}
