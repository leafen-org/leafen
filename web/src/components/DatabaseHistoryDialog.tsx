import { titleWithClosedMentions } from "@/lib/closedMentions";
import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { ContentGraph } from "@/contentGraph";
import { MenuIcon, X } from "@/icons/leafen";
import { activeDateLocale } from "@/lib/i18n";
import { useOverlayLayer } from "@/lib/overlayLayer";
import {
  groupPageHistoryVersions, pageHistoryAppActors, pageHistoryAuthorKey, pageHistoryAuthorOf, pageHistoryTimeLabel, type PageHistoryGrouping,
} from "@/lib/pageHistoryGroups";
import { pageHistoryTableKey, type PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import { inlineDatabaseName } from "@/lib/inlineDatabaseFullPage";
import { databaseBlockMembers } from "@/lib/nativeDataSourceManagement";
import { databaseUpdateSourceIds } from "@/lib/databaseUpdateSources";
import { useOpenPageGraphStore, usePageGraphSelect } from "@/lib/pageGraphStore";
import { pagePresenceColor } from "@/lib/pagePresenceModel";
import { readPageHistoryDatabaseAt } from "@/lib/pageHistoryService";
import { userErrorText } from "@/lib/settingsErrors";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { personLabel } from "@/lib/peopleDirectory";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import type { PageHistoryDatabase, PageHistoryVersion } from "@/pageHistoryWire.generated";
import type { Session } from "@/types";
import { readWorkspaceActivities } from "@/workspaceActivityApi";
import { workspaceActivityBounds, type WorkspaceActivityActorProfile, type WorkspaceActivityRecord } from "@/workspaceActivityWire.generated";
import { untitledDatabaseSourcesName } from "./editor/databaseTitles";
import { PageHistoryChangeNav } from "./PageHistoryChangeNav";
import { PageHistoryDatabasePage } from "./PageHistoryDatabasePage";
import { PageHistoryRelationRows, pageHistoryRelationRows, type HistoryRelationRows } from "./pageHistoryRelationRows";
import { severalSources } from "./PageHistoryInlineDatabase";
import { PageHistoryVersionList } from "./PageHistoryVersionList";
import { usePageHistoryRowOpen } from "./PageHistoryRowOpen";
import { PageHistoryTouch, usePageHistoryTouchTimes } from "./PageHistoryTouch";
import { pageHistoryTimeWords } from "./pageHistoryTimeWords";
import { useSidebarLayout } from "./shell/AppShell";
import previewStyles from "./PageHistoryPreview.module.css";
import fontStyles from "./PageHistoryPreviewFont.module.css";
import styles from "./UpdatesPanelHistory.module.css";
import { listed as inList } from "@/lib/sentenceGap";

/** The inline database opened alone whose own history this is. */
export type DatabaseHistoryTarget = { pageId: string; workspaceId: string; blockId: string; sourceId: string; title: string };

/**
 * An inline database's own version history: "버전 기록" over the database's name, its own versions
 * only — its rows made and edited, its views and properties, itself — the
 * rows the version made or changed outlined and stepped through ("1 / 2개
 * 변경 사항"). Its versions are its own updates, by the minute as a page's
 * are: those of each of its own sources, a database of two listing both sources'
 * row edits; not those of the sources it links. Each version
 * reads as the database opened alone, as a full-page database's version
 * does (one of one source and two of several): its name
 * — one of several with none of its own "제목 없음" over the list and its
 * sources' names faded in the preview — over its tabs and the shown tab's
 * table then (PageHistoryDatabasePage).
 */
export function DatabaseHistoryDialog({ database, session, initialId, onClose: onClosed }: {
  database: DatabaseHistoryTarget;
  session: Session;
  /** The update it opens at, as an update's "버전 보기" asks; the latest otherwise. */
  initialId?: string;
  onClose: () => void;
}) {
  const { t } = useTranslation(["updatesPanel", "common"]);
  usePeopleDirectoryRevision();
  const titleId = useId();
  const panelRef = useRef<HTMLDivElement>(null);
  const timelineCloseRef = useRef<HTMLButtonElement>(null);
  const canvasRef = useRef<HTMLDivElement>(null);
  const [items, setItems] = useState<WorkspaceActivityRecord[]>([]);
  const [profiles, setProfiles] = useState<Record<string, WorkspaceActivityActorProfile>>({});
  const [cursor, setCursor] = useState("");
  const [loading, setLoading] = useState(true);
  const [grouping, setGrouping] = useState<PageHistoryGrouping>("minute");
  const [selectedId, setSelectedId] = useState(initialId ?? "");
  const [preview, setPreview] = useState<{ at: number; database: PageHistoryDatabase | null; rows: HistoryRelationRows } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [timelineOpen, setTimelineOpen] = useState(true);
  // A touch screen's is the page history's touch "기록" (PageHistoryTouch), with nothing to restore.
  const touch = useSidebarLayout(true).touch;
  const [touchVersionOpen, setTouchVersionOpen] = useState(false);
  const touchTimes = usePageHistoryTouchTimes();
  const { onClose, openRow } = usePageHistoryRowOpen(onClosed);
  const touchDoneRef = useRef<HTMLButtonElement>(null);
  // Its sources, its own and those it links, from its block on the open
  // page; its versions are its own sources' updates (databaseUpdateSourceIds).
  const blockOf = useCallback((graph: ContentGraph) => graph.blocks.find((candidate) => candidate.id === database.blockId), [database.blockId]);
  const block = usePageGraphSelect(useOpenPageGraphStore(), blockOf);
  const members = useMemo(() => {
    const { own, linked } = block ? databaseBlockMembers(block) : { own: [], linked: [] };
    const ids = [...own, ...linked.map((member) => member.dataSourceId)];
    return ids.length > 0 ? ids : [database.sourceId];
  }, [block, database.sourceId]);
  const sourceIds = databaseUpdateSourceIds(block, database.sourceId);
  const ownName = block && members.length > 1 ? inlineDatabaseName(block, members.map((id) => ({ id, title: "" }))).title.trim() : "";

  const read = (after: string, signal?: AbortSignal) => {
    setLoading(true);
    return readWorkspaceActivities(session, database.workspaceId, after, signal ?? new AbortController().signal,
      { sourceId: sourceIds, limit: workspaceActivityBounds.maxLimit }).then((result) => {
      setItems((current) => after ? [...current, ...result.items] : result.items);
      setProfiles((current) => ({ ...current, ...Object.fromEntries(result.actorProfiles.map((profile) => [profile.userId, profile])) }));
      setCursor(result.nextCursor);
    }, (caught) => { if (!signal?.aborted) setError(userErrorText(caught, t("updatesPanel:versions.loadFailed"))); })
      .finally(() => { if (!signal?.aborted) setLoading(false); });
  };
  useEffect(() => {
    const controller = new AbortController();
    void read("", controller.signal);
    return () => controller.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sourceIds, database.workspaceId, session]);

  // Each update is a version of the database at each minute its changes
  // were in, its last change's of that minute, by whoever made it, as a
  // page's history lists a page's: an update spans ten minutes, and a row
  // edited at 6:01, 6:02 and 6:03 was one version at 6:03 (its times,
  // workspace_activity_times.go). Its last is the update's own, which its
  // "버전 보기" opens at.
  const [versions, itemOf] = useMemo(() => {
    const byVersion = new Map<string, WorkspaceActivityRecord>();
    const listed = items.flatMap((item) => {
      const times = item.times?.length ? item.times : [Date.parse(item.occurredAt)];
      return times.map((createdAt, index): PageHistoryVersion => {
        const id = index === times.length - 1 ? item.id : `${item.id}@${createdAt}`;
        byVersion.set(id, item);
        return {
          id, pageId: database.pageId, versionCursor: 0, revision: 0, actorId: item.actorId,
          source: item.entityType, createdAt, connectionName: item.through ?? "",
          ...(item.integrationsOnly ? { connectionKind: "integration" as const, connectionName: inList(item.integrations ?? []) } : {}),
        };
      });
    });
    return [listed.sort((left, right) => right.createdAt - left.createdAt), byVersion] as const;
  }, [database.pageId, items]);
  const groups = useMemo(() => groupPageHistoryVersions(versions, grouping === "bookmark" ? "minute" : grouping, pageHistoryAppActors(profiles)),
    [grouping, profiles, versions]);
  const selectedGroup = groups.find((group) => group.versionIds.includes(selectedId)) ?? (selectedId ? undefined : groups[0]);
  const at = selectedGroup?.version.createdAt ?? 0;

  useEffect(() => {
    if (!at) return;
    const controller = new AbortController();
    setPreview(null);
    readPageHistoryDatabaseAt(session, database.pageId, database.blockId, at, controller.signal).then(
      (result) => setPreview({ at, database: result.database ?? null, rows: pageHistoryRelationRows(result) }),
      (caught) => { if (!controller.signal.aborted) setError(userErrorText(caught, t("updatesPanel:versions.loadFailed"))); },
    );
    return () => controller.abort();
  }, [at, database.blockId, database.pageId, session, t]);

  // The rows the version made or changed, outlined in their table, each in
  // its maker's color as a page's preview colors them: a new row its adder's,
  // a changed one its last changer's.
  const [rowChanges, rowMakers] = useMemo(() => {
    const table = preview?.database;
    const makers = new Map<string, string>();
    if (!table || !selectedGroup) return [undefined, makers] as const;
    const changes = new Map<string, "added" | "changed">();
    for (const version of [...versions].reverse()) {
      const item = itemOf.get(version.id);
      if (!item || !selectedGroup.versionIds.includes(version.id) || item.entityType !== "page") continue;
      const author = pageHistoryAuthorOf(version);
      if (author && (item.action === "create" || changes.get(item.entityId) !== "added")) makers.set(item.entityId, pageHistoryAuthorKey(author));
      changes.set(item.entityId, item.action === "create" || changes.get(item.entityId) === "added" ? "added" : "changed");
    }
    const marked = (rows: PageHistoryDatabase["rows"]) => (rows ?? []).map((row): PageHistoryRowMark => ({ row, change: changes.get(row.id) }));
    // Each table by its key, as a page's preview keys them (pageHistoryTableKey).
    return [new Map([[table.blockId, marked(table.rows)], ...(table.sources ?? [])
      .filter((source) => source.dataSourceId !== table.dataSourceId && !source.linked)
      .map((source) => [pageHistoryTableKey(table.blockId, source.dataSourceId ?? ""), marked(source.rows)] as const)]), makers] as const;
  }, [itemOf, preview?.database, selectedGroup, versions]);

  // Focus enters at the timeline's "타임라인 닫기", as in the page's history window (PageHistoryDialog).
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: panelRef, initialFocus: touch ? touchDoneRef : timelineCloseRef,
    onEscape: touch && touchVersionOpen ? () => setTouchVersionOpen(false) : onClose,
  });
  const locale = activeDateLocale();
  const timeLabel = (createdAt: number) => pageHistoryTimeLabel(createdAt, locale, pageHistoryTimeWords(t));
  // An app's own account reads "〈앱〉 (앱)", as in the page's history.
  const actorLabel = (actorId: string) => (profiles[actorId]?.app ? t("updatesPanel:versions.byApp", { name: profiles[actorId].displayName }) : profiles[actorId]?.displayName)
    || (actorId === session.user.id ? session.user.name || t("updatesPanel:rows.bySelf") : personLabel(actorId, undefined, false));
  const timelineToggle = (open: boolean) => (
    <button ref={open ? undefined : timelineCloseRef} type="button" className={styles.historyTimelineToggle} data-history-timeline-toggle
      aria-label={t(open ? "updatesPanel:versions.openTimeline" : "updatesPanel:versions.closeTimeline")}
      title={t(open ? "updatesPanel:versions.openTimeline" : "updatesPanel:versions.closeTimeline")}
      onClick={() => setTimelineOpen(open)}>
      <MenuIcon size="regular" aria-hidden="true" />
    </button>
  );
  if (typeof document === "undefined") return null;
  const appShell = document.querySelector<HTMLElement>("[data-app-main]")?.parentElement ?? document.body;
  // One of several sources goes by its own name, or, with none, "제목 없음" over the list and its sources' names in the preview.
  const several = members.length > 1;
  const listTitle = several ? ownName || t("common:labels.untitled") : titleWithClosedMentions(database.title).trim();
  const title = listTitle || untitledPageDisplayTitle({ kind: "database" });
  const current = selectedGroup !== undefined && selectedGroup === groups[0];
  const latest = selectedGroup?.authors[0];
  const shown = preview?.database && preview.at === at ? preview.database : null;
  const heading = !shown ? "" : ownName || (severalSources(shown)
    ? untitledDatabaseSourcesName((shown.sources ?? []).map((source) => source.linked ? { title: source.title, linked: true as const } : source.title))
    : titleWithClosedMentions(shown.title.trim() || database.title.trim()));
  const table = shown ? (
    <article className={`${previewStyles.historyPreviewDocument} ${fontStyles.font}`} data-history-full-page-database="true">
      <h1 data-history-untitled={ownName || !severalSources(shown) ? undefined : "true"}>{heading || untitledPageDisplayTitle({ kind: "database" })}</h1>
      {/* Its relations name their rows, with their icons, as the server read them for this reader, as a page's version does. */}
      <PageHistoryRelationRows.Provider value={preview?.rows ?? pageHistoryRelationRows(null)}>
        <PageHistoryDatabasePage database={shown} rowChanges={rowChanges} workspaceId={database.workspaceId}
          colorOf={(marked) => {
            const key = (marked && "row" in marked && rowMakers.get(marked.row)) || (latest && pageHistoryAuthorKey(latest));
            return key ? pagePresenceColor(key) : undefined;
          }} />
      </PageHistoryRelationRows.Provider>
    </article>
  ) : null;
  if (touch) {
    return createPortal(
      <PageHistoryTouch panelRef={panelRef} zIndex={zIndex} titleId={titleId} doneRef={touchDoneRef}
        groups={groups} label={touchTimes.line} loading={loading}
        hasMore={Boolean(cursor)} onLoadMore={() => { if (!loading) void read(cursor); }}
        onChoose={(group) => { setSelectedId(group.version.id); setTouchVersionOpen(true); }}
        onClose={onClose} onOpenRow={openRow}
        version={touchVersionOpen && selectedGroup ? {
          title: touchTimes.title(selectedGroup.version.createdAt), error,
          onDone: () => setTouchVersionOpen(false), preview: table,
        } : null} />,
      appShell,
    );
  }
  return createPortal(
    <div ref={panelRef} className={styles.historyWindow} style={{ zIndex }} data-page-history="true" data-database-history={database.blockId}
      data-history-timeline={timelineOpen ? undefined : "closed"} role="dialog" aria-modal="true" aria-labelledby={titleId}>
      {timelineOpen ? <PageHistoryVersionList timelineToggle={timelineToggle(false)} titleId={titleId} pageTitle={listTitle}
        groups={groups} grouping={grouping} onGrouping={setGrouping} selectedId={selectedGroup?.version.id ?? ""}
        onSelect={setSelectedId} actorLabel={actorLabel} timeLabel={timeLabel} loading={loading}
        hasMore={Boolean(cursor)} onLoadMore={() => { if (!loading) void read(cursor); }}
        bookmarks={{ items: [], selectedId: "", canEdit: false, name: () => "", time: () => "",
          onSelect: () => {}, onBookmarkVersion: () => {}, onRename: () => {}, onDelete: () => {} }} /> : null}
      <section className={styles.historyPreviewPane} aria-label={t("updatesPanel:versions.previewAria")}>
        <div className={styles.historyPreviewHeader}>
          {timelineOpen ? null : timelineToggle(true)}
          <span className={styles.historyPreviewTime}>{selectedGroup ? timeLabel(selectedGroup.version.createdAt) : ""}</span>
          {current ? <span className={styles.historyPreviewState} data-history-preview-kind="current">{t("updatesPanel:versions.currentVersion")}</span> : null}
          {error ? <span className={styles.historyPreviewError} role="alert">{error}</span> : null}
          <span className={styles.historyPreviewActions}>
            <button type="button" className={styles.historyClose} onClick={onClose} aria-label={t("updatesPanel:versions.closeHistory")}>
              <X size="regular" />
            </button>
          </span>
        </div>
        <div ref={canvasRef} className={`${styles.historyPreviewCanvas} nscroll`} data-page-history-preview>
          {table ?? (!loading && groups.length === 0 ? (
            <div className={styles.historyPreviewChoose}><strong>{title}</strong><span>{t("updatesPanel:empty.noPageHistoryYet")}</span></div>
          ) : null)}
        </div>
        {selectedGroup ? <PageHistoryChangeNav canvasRef={canvasRef} versionKey={`${selectedGroup.version.id}:${preview?.at ?? 0}`} /> : null}
      </section>
    </div>,
    appShell,
  );
}
