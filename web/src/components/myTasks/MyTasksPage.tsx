import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { TopBar } from "@/components/page/TopBar";
import { TopBarLock } from "@/components/page/TopBarLock";
import { styles as topBarStyles } from "@/components/page/topBarStyles";
import type { DatabaseLockControls } from "@/components/database/databaseStructureLock";
import { useProductPages } from "@/components/product/productPagesContext";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { CheckboxIcon, Star, StarFilled, TaskPileIcon } from "@/icons/leafen";
import { setDocumentChrome } from "@/lib/documentChrome";
import { ADD_TO_PEEK_PARAM, pagePeekHref } from "@/lib/pagePeek";
import { pushRoute } from "@/lib/router";
import { workspaceHomeHref } from "@/lib/workspaceHomeAddress";
import { MyTasksDatabaseView } from "./MyTasksDatabaseView";
import { MyTasksHead, type MyTasksCover } from "./MyTasksHead";
import { taskOpenHref } from "./taskOpenHref";
import { useMyTaskActions } from "./useMyTaskActions";
import { useMyTasksRead } from "./useMyTasksRead";
import type { Session } from "@/types";
import styles from "./MyTasksPage.module.css";

/**
 * "내 작업": the tasks
 * assigned to you in the task databases you pick as its sources (at most
 * ten), in a database view of their own (MyTasksDatabaseView), and "새 작업"
 * asking which source it goes in (useMyTaskActions). Until you pick a source
 * the view's tools stay, "새 작업" dim, over what it shows and a link to pick
 * them.
 */
// A task opens beside this page, its database named in the peek's bar to move it to another; a touch screen's as its page.
const myTaskHref = (rowId: string) => taskOpenHref(rowId, (id) => `${pagePeekHref(id)}&${ADD_TO_PEEK_PARAM}=true`);

export default function MyTasksPage() {
  const pages = useProductPages();
  const session = pages?.session;
  const workspaceId = pages?.workspaceId;
  const read = useMyTasksRead(session, workspaceId);
  if (!session || !workspaceId) return null;
  return <MyTasksPageBody session={session} workspaceId={workspaceId} read={read} />;
}

function MyTasksPageBody({ session, workspaceId, read }: { session: Session; workspaceId: string; read: ReturnType<typeof useMyTasksRead> }) {
  const { t } = useTranslation("myTasks");
  const [lock, setLock] = useState<DatabaseLockControls | null>(null);
  const [favorite, setFavorite] = useState<{ on: boolean; change(next: boolean): void } | null>(null);
  const onFavorite = useCallback((on: boolean, change: (next: boolean) => void) => setFavorite({ on, change }), []);
  const [cover, setCover] = useState<MyTasksCover | null>(null);
  const actions = useMyTaskActions({ session, workspaceId, read, openHref: myTaskHref });
  const { sources, tasks, failed } = read;
  const { phone, touch } = useSidebarLayout();

  useEffect(() => { setDocumentChrome({ title: t("title") }); }, [t]);

  // With no source the page's own empty screen under the view stands alone, no group heads nor "no results" over it,
  // grouped or not.
  const noSourceRows = () => null;
  // Until its tasks and its views are there: the tab a new person's view has, and that they are being read.
  const bar = (
    <div className={styles.bar}>
      <span className={styles.viewTab}><CheckboxIcon size="small" aria-hidden="true" />{t("viewName")}</span>
      <div className={styles.tools}>{actions.newTaskButton}</div>
    </div>
  );
  const loading = <p className={styles.note} role="status">{t("loading")}</p>;
  return (
    <>
      <TopBar title={t("title")} crumbs={lock?.locked ? <TopBarLock unlockedForMe={lock.unlockedForMe} onLockAgain={lock.relock}
        onUnlockForMe={lock.unlockForMe} onUnlockForEveryone={lock.unlockForEveryone} /> : touch ? <MyTasksCrumbs home={!phone} workspaceId={workspaceId} /> : <></>} screenActions={favorite ? (
        <button type="button" className={topBarStyles.iconAction} aria-label={t("favorite")} title={t("favorite")} aria-pressed={favorite.on} data-favorite={favorite.on ? "true" : undefined}
          data-my-tasks-favorite onClick={() => favorite.change(!favorite.on)}>
          {favorite.on ? <StarFilled size="regular" aria-hidden="true" /> : <Star size="regular" aria-hidden="true" />}
        </button>
      ) : null} />
      <main className={styles.page} data-my-tasks-page>
        <MyTasksHead workspaceId={workspaceId} title={t("title")} titleClassName={styles.title} cover={cover} />
        {!sources || !tasks ? bar : null}
        {failed ? (
          <div className={styles.empty} role="alert">
            <p>{t("failed")}</p>
            <button type="button" className={styles.emptyButton} onClick={read.reload}>{t("tryAgain")}</button>
          </div>
        ) : !sources || !tasks ? loading : (
          <>
            <MyTasksDatabaseView session={session} workspaceId={workspaceId} tasks={tasks} sources={actions.picked} waiting={<>{bar}{loading}</>}
              newRowControl={actions.newTaskButton} emptyRows={actions.empty ? noSourceRows : actions.noMatchingTasks}
              sourceSettings={actions.sourceSettings} settingsFoot={actions.settingsFoot} onLockControls={setLock}
              onFavorite={onFavorite} onCover={setCover} onOpenRow={(rowId) => pushRoute(myTaskHref(rowId))}
              onChanged={read.reload} onTaskMade={read.taskMade} />
            {actions.empty ? (
              <div className={styles.empty} data-my-tasks-empty="sources">
                <TaskPileIcon size="empty" className={styles.emptyArt} aria-hidden="true" />
                <p>{t("emptySources")}</p>
                <button type="button" className={styles.emptyLink} onClick={actions.openSources} data-my-tasks-configure>{t("configureSources")}</button>
              </div>
            ) : null}
          </>
        )}
      </main>
      {actions.dialogs}
    </>
  );
}

// A touch screen's bar names the page where it sits, under Home, as a page's
// path does; a phone's, the page alone. A desktop's bar leaves it to the title.
function MyTasksCrumbs({ home, workspaceId }: { home: boolean; workspaceId: string }) {
  const { t } = useTranslation(["myTasks", "sidebar"]);
  return (
    <>
      {home ? (
        <span className={topBarStyles.crumbWrap}>
          <a className={topBarStyles.crumb} href={workspaceHomeHref(workspaceId)} onClick={(event) => { event.preventDefault(); pushRoute(workspaceHomeHref(workspaceId)); }}>
            <span className={topBarStyles.crumbLabel}>{t("sidebar:home")}</span>
          </a>
        </span>
      ) : null}
      <span className={topBarStyles.crumbWrap}>
        {home ? <span className={topBarStyles.sep} aria-hidden="true">/</span> : null}
        <span className={topBarStyles.crumb} data-topbar-current-page>
          {/* Its mark as a page's path draws a page's icon, 18px. */}
          <span className={topBarStyles.crumbIcon} data-topbar-crumb-icon aria-hidden="true"><CheckboxIcon pixels={18} /></span>
          <span className={topBarStyles.crumbLabel}>{t("title")}</span>
        </span>
      </span>
    </>
  );
}
