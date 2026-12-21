import { titleWithClosedMentions } from "@/lib/closedMentions";
import { Fragment } from "react";
import { useTranslation } from "react-i18next";
import { useHoverTip } from "@/components/IconTipButton";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { useProductPagesNow } from "@/components/product/productPagesStore";
import type { DatabaseMyTask, DatabaseMyTaskSource } from "@/databaseToolbarConfigWire.generated";
import { LockIcon } from "@/icons/leafen";
import { pageHref } from "@/lib/navigation";
import { pathParent } from "@/lib/pagePathPieces";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { pushRoute } from "@/lib/router";
import { knownTeamspaceName } from "@/lib/teamspaceNames";
import { TIP_WAIT } from "@/lib/tipTiming";
import type { Page } from "@/types";
import { MyTaskDatabaseIcon } from "./MyTaskSourcesDialog";
import styles from "./MyTasksPage.module.css";

/**
 * A task's source: its database's icon and name, underlined as a link to its
 * database's own page, which a press or a touch opens there — never its
 * value's box, as it is no value of the task's (a ⌘ or Ctrl press opens a new tab).
 * The pointer resting on it brings the dark tip naming where the database
 * sits (MyTaskSourcePath), centred 6px under the box the link stands in — a
 * table's cell, a list's or a card's field — after a row's wait; leaving it
 * or a press takes the tip. A touch has none.
 */
export function MyTaskSourceValue({ task, source }: { task: DatabaseMyTask; source?: DatabaseMyTaskSource }) {
  const href = pageHref(task.pageId);
  const pagesNow = useProductPagesNow();
  const tip = useHoverTip({ delay: TIP_WAIT.row });
  return (
    <a className={styles.source} href={href} draggable={false} data-my-task-source-value onClick={(event) => {
      event.stopPropagation();
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      event.preventDefault();
      pushRoute(href);
    }} onPointerEnter={(event) => {
      if (event.pointerType !== "mouse") return;
      const link = event.currentTarget;
      tip.enter(link.closest<HTMLElement>("[data-cell-editor], [data-value-type]") ?? link,
        <MyTaskSourcePath place={myTaskSourcePlace(task, source, pagesNow()?.pages ?? [])} />);
    }} onPointerLeave={tip.leave}>
      <MyTaskDatabaseIcon icon={task.databaseIcon} iconType={task.databaseIconType} size={20} onlyReader={task.databaseOnlyReader === true} />
      <span className={styles.sourceName}>{titleWithClosedMentions(task.databaseTitle)}</span>
      {tip.tip}
    </a>
  );
}

type PathPiece = { key: string; title: string; icon?: Pick<Page, "icon" | "iconType">; database?: boolean };

/** Where a task's database sits: its top (the reader's private pages or its teamspace) and the pages down to it. */
export type MyTaskSourcePlace = { top: { private: true } | { teamspace: string } | null; pieces: PathPiece[] };

/**
 * A task's database's place, top first: the pages above it as the reader's
 * page list holds them, each with its icon — a full-page database is the
 * last of them, an inline one comes after the page holding it — and from
 * the top page, its teamspace, or the reader's private pages when only the
 * reader opens it. Where the list doesn't hold its page, the titles its
 * source names (the sources window's path) stand without icons.
 */
export function myTaskSourcePlace(task: DatabaseMyTask, source: DatabaseMyTaskSource | undefined, pages: readonly Page[]): MyTaskSourcePlace {
  const byId = new Map(pages.map((page) => [page.id, page]));
  const database: PathPiece = { key: `database:${task.dataSourceId}`, title: titleWithClosedMentions(task.databaseTitle).trim() || untitledPageDisplayTitle("database"),
    icon: { icon: task.databaseIcon, iconType: task.databaseIconType }, database: true };
  const page = byId.get(task.pageId);
  if (!page) {
    const above = (source?.path ?? []).map((title, index) => ({ key: `path:${index}`, title: titleWithClosedMentions(title) || untitledPageDisplayTitle("page") }));
    return { top: null, pieces: [...above, database] };
  }
  const chain: Page[] = [];
  const seen = new Set<string>();
  for (let at: Page | undefined = page; at && !seen.has(at.id); at = pathParent(at, (id) => byId.get(id))) {
    seen.add(at.id);
    chain.unshift(at);
  }
  const head = chain[0];
  const pieces = chain.filter((at) => at.id !== page.id || page.kind !== "database").map((at): PathPiece => ({
    key: at.id, title: at.title.trim() || untitledPageDisplayTitle(at.kind === "database" ? "database" : "page"), icon: at,
  }));
  const teamspace = head.teamspaceId ? knownTeamspaceName(head.teamspaceId) : "";
  const top = teamspace ? { teamspace } : !head.teamspaceId && (source?.onlyReader ?? task.databaseOnlyReader) ? { private: true as const } : null;
  return { top, pieces: [...pieces, database] };
}

/**
 * The path the dark tip under a task's source names: "🔒 개인 페이지" (a
 * lock on a dim chip) or the teamspace, then each page and the database
 * with its icon, "/" between, each name cut at its end.
 */
export function MyTaskSourcePath({ place }: { place: MyTaskSourcePlace }) {
  const { t } = useTranslation("sidebar");
  return (
    <span className={styles.sourcePath} data-my-task-source-path>
      {place.top ? (
        <span className={`${styles.sourcePathPiece} ${styles.sourcePathTop}`}>
          {"private" in place.top ? <span className={styles.sourcePathLock}><LockIcon size="micro" weight="fill" aria-hidden="true" /></span> : null}
          <span className={styles.sourcePathName}>{"private" in place.top ? t("privatePages") : place.top.teamspace}</span>
        </span>
      ) : null}
      {place.pieces.map((piece, index) => (
        <Fragment key={piece.key}>
          {index > 0 || place.top ? <span className={styles.sourcePathSlash} aria-hidden="true">/</span> : null}
          <span className={styles.sourcePathPiece}>
            {piece.icon ? (
              <span className={styles.sourcePathIcon} aria-hidden="true">
                <PageIconGlyph page={{ icon: piece.icon.icon, iconType: piece.icon.iconType || "none" }} size={16} box={18} emojiBox={18}
                  fallback={piece.database ? "database" : "file"} />
              </span>
            ) : null}
            <span className={styles.sourcePathName}>{piece.title}</span>
          </span>
        </Fragment>
      ))}
    </span>
  );
}
