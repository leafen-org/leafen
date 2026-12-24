import { filePreviewWidth, useWorkspaceFile } from "@/lib/fileUrls";
import type { PageHistorySnapshotResponse } from "@/pageHistoryWire.generated";
import type { Page } from "@/types";
import { PageIconGlyph, usePageIconImage } from "./page/PageIcon";
import { coverImage } from "./page/pagePresentation";
import styles from "./PageHistoryCover.module.css";

/**
 * A version's cover, over its head as its page's stands: across the whole
 * preview from its top. One whose picture the reader isn't given — gone since,
 * or taken off the page before its versions kept their pictures — isn't there,
 * as on a version without one.
 */
export function PageHistoryCover({ preview }: { preview: PageHistorySnapshotResponse }) {
  const { url, failedStatus } = useWorkspaceFile(preview.cover, ["data:image/"], { width: filePreviewWidth(window.innerWidth) });
  if (!preview.cover || failedStatus) return null;
  return (
    <div className={styles.cover} aria-hidden="true" data-history-cover
      style={{ backgroundImage: coverImage(preview.cover, url), backgroundPositionY: `${preview.coverPosition ?? 50}%` }} />
  );
}

/**
 * A version's icon as its page's head shows it; one whose picture the reader isn't given isn't there. A full-page
 * database's, on a phone, is the size its page has it there.
 */
export function PageHistoryIcon({ preview, database = false }: { preview: PageHistorySnapshotResponse; database?: boolean }) {
  const page = { icon: preview.icon, iconType: (preview.iconType || "emoji") as Page["iconType"] };
  const { failedStatus } = usePageIconImage(page);
  if (!preview.icon || failedStatus) return null;
  return (
    <div className={database ? styles.databaseIcon : styles.icon} aria-hidden="true" data-history-icon>
      <PageIconGlyph page={page} size={database ? 36 : 78} fallback="none" />
    </div>
  );
}
