"use client";

import { pageIconSource } from "@/lib/pageNames";
import { useEffect, useState, type ReactNode } from "react";
import type { FeedPostService, FeedPostViewers } from "@/lib/feedPostService";
import { editorName } from "@/lib/peopleDirectory";
import type { DbProperty, DbView, Page } from "@/lib/types";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { hasExplicitPageIcon, PageIconGlyph } from "../page/PageIcon";
import { PropValue, type PropertyValueReadContext } from "./PropValue";
import { databaseViewLabels } from "./databaseViewLabels";
import { CardValueTip } from "./CardValueTip";
import { FeedPost } from "./FeedPost";
import { type QueryBounds, visibleViewProperties } from "./query";
import styles from "./databaseSheet";
import { viewShowsPageIcons } from "./CardTitleIcon";
import { CardsLoadMore, type CardsLoadMoreControl } from "./CardsLoadMore";
import { conditionalColorBackground, conditionalColorResolver } from "./conditionalColorModel";
import { viewDisplayName } from "./databaseViewShared";
import { Plus } from "../icons";
import type { Session } from "@/types";
import { useRowDisplayTitle, useUntitledRowName } from "./untitledRowName";
import { usePagesOpen } from "@/lib/publicPageLinks";

export type CurrentDatabaseViewsReadSnapshot = {
  properties: readonly DbProperty[];
  propertyValueContext: PropertyValueReadContext;
  queryBounds: QueryBounds;
};


export function FeedView({
  view,
  rows,
  onOpenRow,
  snapshot,
  posts,
  loadMore,
  onAddRow,
  rowMenu,
}: {
  view: DbView;
  rows: Page[];
  onOpenRow: (pageId: string) => void;
  snapshot: CurrentDatabaseViewsReadSnapshot;
  /** A post's "⋯" opens its row's menu, the one the database's other views open. */
  rowMenu?: { open(rowId: string, trigger: HTMLElement): void; menu: ReactNode };
  /** "더 불러오기" after the first posts and their "+ 새 페이지". */
  loadMore?: CardsLoadMoreControl;
  /** Its "+ 새 페이지" after the posts, when it can make one. */
  onAddRow?: () => void;
  posts?: {
    service: FeedPostService | null;
    readOnly: boolean;
    /** Whether the reader may comment on the page the feed is on, and so on its posts, but for one closed to them more. */
    takesComments: boolean;
    /** Where post views are recorded and read: the page holding the rows. */
    analytics?: { workspaceId: string; pageId: string };
    /** Who reads the feed, for a post's discussion. */
    session?: Session;
  };
}) {
  const labels = databaseViewLabels();
  const newPageLabel = useUntitledRowName(), pagesOpen = usePagesOpen();
  const rowTitle = useRowDisplayTitle();
  // "페이지 아이콘 표시", "작성자 표시" and "속성 줄바꿈".
  const showIcons = viewShowsPageIcons(view.config ?? {});
  const showAuthor = view.config?.feedShowAuthor !== false;
  usePeopleDirectoryRevision(showAuthor); // Someone an import kept by name is named once asked for.
  const wrapProperties = view.config?.wrap === true;
  const [views, setViews] = useState<Record<string, FeedPostViewers>>({});
  const service = posts?.service ?? null;
  const analytics = posts?.analytics;
  const rowKey = rows.map(({ id }) => id).join("\n");
  useEffect(() => {
    if (!service || !analytics || !rowKey) {
      setViews({});
      return;
    }
    const controller = new AbortController();
    service.readViews(analytics.workspaceId, rowKey.split("\n"), controller.signal)
      .then((next) => { if (!controller.signal.aborted) setViews(next); })
      .catch(() => { if (!controller.signal.aborted) setViews({}); });
    return () => controller.abort();
  }, [service, analytics?.workspaceId, rowKey]);
  const properties = snapshot.properties as DbProperty[];
  const visibleProperties = visibleViewProperties(properties, view, snapshot.queryBounds)
    .filter((property) => property.type !== "title");
  // Its posts' colors read their values as its posts do (conditionalColorModel.ts).
  const postColor = conditionalColorResolver(view.config as Record<string, unknown>, properties, snapshot.propertyValueContext, snapshot.queryBounds);
  return (
    <div
      className={styles.feedView}
      role="feed"
      aria-label={labels.feedViewAria(viewDisplayName(view))}
      data-feed-view
    >
      {rows.map((row) => {
        const title = rowTitle(row);
        const tint = postColor(row);
        return (
          <FeedPost
            key={row.id}
            background={tint ? { color: tint.color, value: conditionalColorBackground(tint.color) } : undefined}
            rowId={row.id}
            title={title}
            untitled={!row.title}
            // A post shows its page's own icon only, and its author by name.
            icon={showIcons && hasExplicitPageIcon(pageIconSource(row)) ? <PageIconGlyph page={pageIconSource(row)} size={24} emojiBox={26} /> : undefined}
            author={showAuthor && row.createdBy ? editorName(row.createdBy, snapshot.propertyValueContext.userId ?? "") : undefined}
            authorId={row.createdBy || undefined}
            // "작성자 표시" off takes the whole line away, its time with the name.
            createdAt={showAuthor ? row.createdAt : undefined}
            updatedAt={row.updatedAt}
            bodyRevision={row.bodyRevision}
            views={views[row.id]}
            analytics={analytics}
            onOpen={() => onOpenRow(row.id)}
            onActions={rowMenu && pagesOpen ? (trigger) => rowMenu.open(row.id, trigger) : undefined}
            service={posts?.service ?? null}
            session={posts?.session}
            readOnly={posts?.readOnly ?? true}
            takesComments={posts?.takesComments ?? false}
            properties={visibleProperties.length > 0 ? (
              <div className={styles.feedItemProperties} data-wrap={wrapProperties ? "true" : undefined} data-feed-post-properties>
                {visibleProperties.map((property) => (
                  <CardValueTip key={property.id} property={property}>
                    <span className={styles.feedItemValue}>
                      <PropValue context={snapshot.propertyValueContext} row={row} prop={property} interactive={false} />
                    </span>
                  </CardValueTip>
                ))}
              </div>
            ) : null}
          />
        );
      })}
      {/* After the posts, or alone with none, in their column; "더 불러오기" under it, across the view. */}
      {onAddRow ? <button type="button" className={styles.feedNew} data-types-next="" onClick={onAddRow}>
        <Plus size="small" aria-hidden="true" />{newPageLabel}</button> : null}
      {loadMore ? <CardsLoadMore placement="view" {...loadMore} /> : null}
      {rowMenu?.menu}
    </div>
  );
}
