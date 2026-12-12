import { InfoIcon } from "@/icons/leafen";
import { blockAnchor } from "@/lib/blockAddress";
import { pageHref } from "@/lib/navigation";
import { pushRoute } from "@/lib/router";
import { blockItemText } from "./blockItemLabels";
import styles from "./SyncedOriginalGone.module.css";

/**
 * Where a synced copy's original can no longer be had, a quiet box in the
 * copy's place says so, with the way to the page it was on: an original block
 * deleted with a block that held it, or whose page is in the trash, says the
 * page went ("삭제된 페이지 보기" opening that page at the original's place,
 * the trash's own notice there); a copy of a page's whole body in the trash
 * says that page is in the trash ("페이지 열기"). The copy stays a copy, its
 * content back once its original is.
 */
export function SyncedOriginalGone({ pageId, blockId, pageCopy = false }: {
  /** The page the original was on; "" when it is not known, the box then without a way there. */
  pageId: string;
  /** The original block, for the place on its page. */
  blockId?: string;
  /** A copy of a page's whole body, rather than of a block. */
  pageCopy?: boolean;
}) {
  return <div className={styles.gone} contentEditable={false} data-synced-original-gone>
    <InfoIcon size="wide" aria-hidden="true" className={styles.mark} />
    <span>{blockItemText(pageCopy ? "synced.pageInTrash" : "synced.originalPageDeleted")}
      {pageId ? <>{" "}<button type="button" className={styles.open}
        onClick={() => pushRoute(pageHref(pageId) + (blockId ? blockAnchor(pageId, blockId) : ""))}>
        {blockItemText(pageCopy ? "synced.openPage" : "synced.viewDeletedPage")}</button></> : null}</span>
  </div>;
}
