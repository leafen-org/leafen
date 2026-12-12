import { useTranslation } from "react-i18next";
import { PageCover } from "@/components/page/PageCover";
import { addNextCover } from "@/components/page/coverAdded";
import headerStyles from "@/components/page/PageHeader.module.css";
import type { PagePresentationChange } from "@/components/page/pagePresentation";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PhotoIcon } from "@/icons/leafen";
import type { Page } from "@/types";
import styles from "./MyTasksHead.module.css";

/** "내 작업"'s cover as its views keep it, and the change that writes it, false when it wasn't kept. */
export type MyTasksCover = {
  cover: string;
  coverPosition: number;
  change(next: PagePresentationChange): Promise<boolean>;
};

// A touch screen's "커버 추가" mark drawn across its whole box, as a page's head draws it.
const TOUCH_COVER_MARK = { drawn: [1.875, 3.125, 16.25, 13.75], target: [0, 2.3, 20, 15.4] } as const;

/**
 * "내 작업"'s head as a page's: its cover over it, and over its title the row
 * of its one option, "커버 추가", shown with the pointer over the head (on a
 * touch screen always, and on a phone not at all, the page's "…" being where
 * a phone changes a page). Its cover is its person's (my_task_cover.go).
 */
export function MyTasksHead({ workspaceId, title, titleClassName, cover }: {
  workspaceId: string;
  title: string;
  titleClassName: string;
  cover: MyTasksCover | null;
}) {
  const { t } = useTranslation("pageHeader");
  const { phone, touch } = useSidebarLayout();
  // As a profile's cover is drawn, by its own place in the workspace, its uploads the workspace's.
  const page = cover ? { id: `my-tasks:${workspaceId}`, workspaceId, title, cover: cover.cover, coverPosition: cover.coverPosition } as Page : null;
  return (
    <div className={styles.head} data-has-cover={cover?.cover ? "true" : "false"} data-my-tasks-head>
      {page?.cover && cover ? <div className={styles.cover}><PageCover page={page} onChange={(change) => cover.change(change)} /></div> : null}
      {/* The row keeps its room while the views are read, the title staying where it stands. */}
      {!cover?.cover && !phone ? (
        <div className={styles.controls} role="toolbar" aria-label={t("pageOptions")}>
          {cover ? (
            <button type="button" className={headerStyles.ctrlBtn} aria-label={t("addPageCover")} data-page-header-control
              onClick={() => addNextCover(cover.cover, (next) => void cover.change(next))}>
              <PhotoIcon size="tiny" weight="fill" frame={touch ? TOUCH_COVER_MARK : undefined} aria-hidden="true" />
              <span>{t("addCover")}</span>
            </button>
          ) : null}
        </div>
      ) : null}
      <h1 className={titleClassName}>{title}</h1>
    </div>
  );
}
