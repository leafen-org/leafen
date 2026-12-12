import { useTranslation } from "react-i18next";
import { Plus } from "@/icons/leafen";
import { openPageShare } from "@/components/page/pageShareEvents";
import type { Page } from "@/types";
import { styles } from "./sidebarStyles";

/**
 * The shared pages' section with none shared yet holds one row, "+ 공동 작업
 * 시작하기":
 * it makes a private page at the top, opened, and opens that page's share
 * window over it. A page made with none shared moves the
 * row away once it is shared.
 */
export function SidebarStartCollaboration({ creating, onAddPrivatePage }: {
  creating: boolean;
  /** A private page made at once and opened (the private pages' "+"), answered with the page. */
  onAddPrivatePage: () => Promise<Page | null> | void;
}) {
  const { t } = useTranslation("sidebar");
  return (
    <button type="button" className={styles.emptyTreeAction} disabled={creating} data-sidebar-start-collaboration
      onClick={() => void Promise.resolve(onAddPrivatePage()).then((page) => {
        if (page) openPageShare({ pageId: page.id });
      }, () => undefined)}>
      <Plus size="small" aria-hidden="true" />
      <span>{t("startCollaboration")}</span>
    </button>
  );
}
