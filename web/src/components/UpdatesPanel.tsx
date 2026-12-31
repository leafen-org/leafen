"use client";

import {
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import {
  ArchiveIcon, DotsHorizontal, DoubleChevronLeft, FilterIcon, InboxAllSeenIcon, InboxFilterCircleIcon, MailIcon, MarkReadIcon, PinIcon,
  PinSlashIcon,
} from "@/icons/leafen";
import { deadlineNoticeIdOf } from "@/lib/deadlines";
import { useWeekStartDay } from "@/lib/displayPreferences";
import { pageHref } from "@/lib/navigation";
import { useProductToast } from "@/lib/productToast";
import { pushRoute } from "@/lib/router";
import { standaloneConsent } from "@/lib/standaloneConsent";
import { unansweredReadText } from "@/lib/unansweredRead";
import { Backdrop, escapeLayerOver, useOverlayLayer } from "@/lib/overlayLayer";
import type { Page, Session } from "@/types";
import chrome from "./UpdatesPanelChrome.module.css";
import styles from "./UpdatesPanelFeed.module.css";
import { InboxFilterMenu, InboxMoreMenu, InboxPageNotifyMenu } from "./updates/InboxMenus";
import { InboxRow } from "./updates/InboxRow";
import { InboxPhoneBar, InboxPhoneEmpty, InboxPhoneFoot } from "./updates/InboxPhoneFrame";
import { askPageDiscussions } from "./comments/commentPanelEvents";
import { noteChangeStep } from "./editor/pageChangeSteps";
import { InboxResizeHandle } from "./updates/InboxResizeHandle";
import { INBOX_WIDTH } from "./updates/inboxDock";
import {
  accessRequestIdOf,
  INBOX_TYPES,
  inboxDiscussionsPage,
  inboxOpenHref,
  actorProfilesById,
  filterInboxTypes,
  groupNotificationActivities,
  guestAskIdOf,
  teamspaceJoinRequestIdOf,
  inboxSection,
  noticeNotifyPageId,
  notificationActivities,
  readInboxFilter,
  storeInboxFilter,
  type InboxState,
  type InboxType,
  type NotificationActivity,
} from "./updates/updatesPanelModel";
import { useUpdatesPanelController } from "./updates/useUpdatesPanelController";
import { useAccessRequestDecisions } from "./updates/useAccessRequestDecisions";
import { useDeadlineAcknowledgements } from "./updates/useDeadlineAcknowledgements";
import { useGuestAsks } from "./updates/useGuestAsks";
import { useTeamspaceJoinAnswers } from "./updates/useTeamspaceJoinAnswers";
import { useWorkspaceActivityController } from "./updates/useWorkspaceActivityController";
import { WorkspaceActivityFeed } from "./updates/WorkspaceActivityFeed";
import { focusedOpener } from "@/lib/lastPress";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { OWN_INBOX } from "./sidebar/useSidebarInbox";

export type UpdatesPanelProps = {
  exiting?: boolean;
  /** Where the sidebar ends, from the screen's start (its right edge in a right-to-left screen), beside which the inbox opens. */
  left?: number;
  onClose: () => void;
  /** A phone's foot: search and a new page, as the sidebar makes them (InboxPhoneFrame.tsx). */
  phoneFoot?: ReactNode;
  /** Docked beside the page, or lying over it; null where it cannot pin. */
  pinned?: boolean | null;
  onPinnedChange?: (pinned: boolean) => void;
  pages: Page[];
  /** Beside the sidebar, or in its column on a phone. */
  /** "phone": a touch phone's whole screen, in a phone app's frame (InboxPhoneFrame.tsx). */
  placement?: "sidebar" | "sidebar-inline" | "phone";
  /**
   * A touch screen wider than a phone's, beside the sidebar: a tablet's
   * head, its ringed filter and "…" with no pin or close; a press outside or the sidebar's inbox closes it.
   */
  touch?: boolean;
  session: Session;
  /** Beside the sidebar, how wide; its edge drags it wider or narrower. */
  width?: number;
  onWidthChange?: (width: number, keep: boolean) => void;
  workspaceId: string;
  /** The workspace's icon, which a notice about the workspace shows, and a phone's top bar. */
  workspaceIcon?: string;
  workspaceName?: string;
};

// An empty list's mark and words: with nothing in it, all notifications say all is seen, as the unread do,
// under a gray check.
const EMPTY_ICONS: Record<InboxState, typeof MailIcon> = {
  inbox: InboxAllSeenIcon, unread: MarkReadIcon, archived: ArchiveIcon, workspace: MailIcon,
};
const EMPTY_WORDS: Record<InboxState, string> = {
  inbox: "unread", unread: "unread", archived: "archived", workspace: "workspace",
};

/**
 * The inbox: a 390px panel beside the sidebar, its title and pin, close,
 * filter and more buttons on top, then this week's notifications and the
 * earlier ones. Pinned, it docks beside the page; otherwise it lies over it
 * and a press outside closes it.
 */
export function UpdatesPanel({
  exiting = false,
  left = 0,
  onClose,
  phoneFoot,
  pinned = null,
  onPinnedChange,
  pages,
  placement = "sidebar",
  touch = false,
  session,
  width = INBOX_WIDTH,
  onWidthChange,
  workspaceId,
  workspaceIcon,
  workspaceName = "",
}: UpdatesPanelProps) {
  const { t } = useTranslation(["updatesPanel", "common", "rowMenu"]);
  const { notify } = useProductToast();
  const inline = placement === "sidebar-inline";
  const sheet = placement === "phone";
  const wideTouch = touch && placement === "sidebar";
  const docked = !inline && pinned === true;
  const titleId = useId();
  const panelRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const shadeRef = useRef<HTMLDivElement>(null);
  const restoreFocusRef = useRef<HTMLElement | null>(null);
  // A notice opened its place: the inbox's button gets no focus back as the inbox closes (closeForTarget);
  // opened again before it is gone, it gives it back again.
  const openedTarget = useRef(false);
  useEffect(() => { if (!exiting) openedTarget.current = false; }, [exiting]);
  // What it lists and hides stay as last set, between openings and reloads.
  const [keptState, setStateValue] = useState<InboxState>(() => readInboxFilter(session.user.id).state);
  // A person's own inbox is no workspace's, whose activity it could list.
  const own = workspaceId === OWN_INBOX, state = own && keptState === "workspace" ? "inbox" : keptState;
  const [hidden, setHiddenValue] = useState<ReadonlySet<InboxType>>(() => readInboxFilter(session.user.id).hidden);
  const [menu, setMenu] = useState<{ kind: "filter" | "more"; anchor: HTMLElement } | null>(null);
  const [pageMenu, setPageMenu] = useState<{ anchor: HTMLElement; rowId: string; pageId: string } | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const weekStart = useWeekStartDay();
  const controller = useUpdatesPanelController({ session, state, workspaceId });
  const workspaceActivity = useWorkspaceActivityController({ enabled: state === "workspace", pages, session, workspaceId });
  const activities = useMemo(
    () => notificationActivities(controller.snapshot.items, pages, session.user.id),
    [controller.snapshot.items, pages, session.user.id],
  );
  // The lines kept where they were after their page closed to the reader, which open nothing (keepClosedLines).
  const closedLines = useMemo(() => new Set(controller.snapshot.withoutAccess ?? []), [controller.snapshot.withoutAccess]);
  const requestIds = useMemo(
    () => activities.map(({ notification }) => accessRequestIdOf(notification)).filter(Boolean),
    [activities],
  );
  const requests = useAccessRequestDecisions({ requestIds, session, workspaceId });
  const noticeIds = useMemo(
    () => activities.map(({ notification }) => deadlineNoticeIdOf(notification.activityKey)).filter(Boolean),
    [activities],
  );
  const deadlines = useDeadlineAcknowledgements(noticeIds);
  const guestAskIds = useMemo(() => activities.map(({ notification }) => guestAskIdOf(notification)).filter(Boolean), [activities]);
  const guestAsks = useGuestAsks(guestAskIds, session);
  const joinIds = useMemo(() => activities.map(({ notification }) => teamspaceJoinRequestIdOf(notification)).filter(Boolean), [activities]);
  const joins = useTeamspaceJoinAnswers({ requestIds: joinIds, session, workspaceId });
  const profiles = useMemo(
    () => actorProfilesById(controller.snapshot.actorProfiles),
    [controller.snapshot.actorProfiles],
  );
  const visible = useMemo(() => filterInboxTypes(activities, hidden), [activities, hidden]);
  const groups = useMemo(
    () => groupNotificationActivities(visible, (at) => inboxSection(at, now, weekStart)),
    [now, visible, weekStart],
  );
  const loading = controller.loading && activities.length === 0;
  // The tab reads on as its end scrolls into view.
  const moreRef = useRef<HTMLDivElement>(null);
  const { hasMore } = controller.snapshot;
  const { loadingMore, loadMore } = controller;
  useEffect(() => {
    if (!moreRef.current || !hasMore || loadingMore) return;
    const observer = new IntersectionObserver(([entry]) => { if (entry?.isIntersecting) void loadMore(); },
      { root: moreRef.current.closest("[data-inbox-list]"), rootMargin: "160px" });
    observer.observe(moreRef.current);
    return () => observer.disconnect();
  }, [hasMore, loadingMore, loadMore]);
  const filtered = state !== "inbox" || hidden.size > 0;
  // Every type turned off: the list says so and offers them all back, and
  // "⋯" goes.
  const noTypes = state !== "workspace" && INBOX_TYPES.every((type) => hidden.has(type));
  // With none to show, "⋯" goes too — nothing to mark read or archive; it stays while the list is read.
  const nothingListed = !loading && visible.length === 0;

  function setState(next: InboxState) {
    storeInboxFilter(session.user.id, { state: next, hidden });
    setStateValue(next);
  }

  function showAllTypes() {
    storeInboxFilter(session.user.id, { state, hidden: new Set() });
    setHiddenValue(new Set());
  }

  function toggleType(type: InboxType) {
    const next = new Set(hidden);
    if (next.has(type)) next.delete(type);
    else next.add(type);
    storeInboxFilter(session.user.id, { state, hidden: next });
    setHiddenValue(next);
  }

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => window.clearInterval(timer);
  }, []);

  // Beside the sidebar it takes no focus: the button that opened it keeps it,
  // by a press or a key, and a focus pressed inside it goes with it, to
  // nothing chosen — so its button wears the keyboard's ring after Escape
  // only where the focus stayed on it: 수신함 pressed, then Escape, its button ringed
  // and a letter landing nowhere. A phone's whole-screen sheet takes it,
  // and gives it back.
  useEffect(() => {
    if (!sheet) return;
    restoreFocusRef.current = focusedOpener();
    const frame = window.requestAnimationFrame(() => closeRef.current?.focus());
    return () => window.cancelAnimationFrame(frame);
  }, [sheet]);

  // Lying over the page it is a layer: Escape closes it once nothing opened
  // over it takes the key. Docked or in the sidebar it closes from inside it.
  const layered = !inline && !docked;
  // The sidebar beside it counts as its own for Escape: with the focus back
  // on the sidebar's switcher after its menu closed, Escape closes the inbox. Its shade over the page closes it at a
  // press there, which leaves the focus on the page, nothing focused, where
  // Escape gives it back to its button: the next letter goes
  // nowhere, with no ring on its button. Its trash gives it back instead.
  const { zIndex } = useOverlayLayer(layered, { kind: "panel", ref: panelRef, onEscape: onClose,
    inside: () => [document.querySelector("[data-sidebar-slot]")], modalOwned: () => [shadeRef.current], shadeLeavesPage: true,
    shouldRestoreFocus: () => !openedTarget.current });
  // Beside the sidebar, the sidebar's own menus still open over it:
  // while it lies over the page the sidebar stands just
  // above it, and layers opened later stand above both.
  useLayoutEffect(() => {
    const slot = layered && zIndex !== undefined ? document.querySelector<HTMLElement>("[data-sidebar-slot]") : null;
    if (!slot) return;
    slot.style.zIndex = String(zIndex! + 1);
    return () => { slot.style.zIndex = ""; };
  }, [layered, zIndex]);

  // A phone's sheet gives the focus back to what opened it only from inside
  // it: one left elsewhere stays there. The sheet is gone by now, so focus
  // from inside it is on the body.
  useEffect(() => () => {
    const restore = restoreFocusRef.current;
    restoreFocusRef.current = null;
    const active = document.activeElement;
    const fromInside = !active || active === document.body || !active.isConnected;
    if (restore?.isConnected && fromInside) giveFocusBack({ to: restore, keepScroll: true });
  }, []);

  function onPanelKeyDown(event: ReactKeyboardEvent<HTMLElement>) {
    if (event.defaultPrevented || layered || event.key !== "Escape") return;
    // A menu open over it (the filter, "…") takes the Escape and closes alone.
    if (escapeLayerOver(event.currentTarget, event.nativeEvent)) { event.stopPropagation(); return; }
    event.preventDefault();
    onClose();
  }

  // Opening what a notice points at leaves focus to that place rather than
  // the inbox's button, which lets go of it: a reply's notice
  // opens its thread beside a wide page with no field given the caret, the
  // next letter going nowhere, and under its block on a narrow one with the
  // caret in its reply field.
  function closeForTarget() {
    restoreFocusRef.current = null;
    openedTarget.current = true;
    const held = document.activeElement;
    if (held instanceof HTMLElement && (panelRef.current?.contains(held) || held.closest("[data-sidebar-slot]"))) held.blur();
    if (!docked) onClose();
  }

  // It asks nothing first, and is taken back by the notice's button or ⌘Z.
  function archiveRead() {
    const { saving, step } = controller.archiveRead();
    const noted = noteChangeStep("inbox", saving, step);
    void saving.then((done) => {
      if (done) notify(t("updatesPanel:inbox.archivedRead"), "default", { label: t("rowMenu:actions.undo"), icon: "none", onClick: () => { noted?.drop(true); void step(false); } });
      else notify(t("updatesPanel:inbox.archiveReadFailed"), "error");
    });
  }

  function openActivity(activity: NotificationActivity) {
    void controller.markRead(activity.notification.id);
    const target = activity.notification.target;
    const discussions = inboxDiscussionsPage(activity.notification);
    if (discussions) {
      askPageDiscussions(discussions.pageId);
      pushRoute(discussions.path);
      closeForTarget();
      return;
    }
    // A question answered outside the workspace (an agent's call to approve) opens as its own screen.
    if (target.startsWith("/") && standaloneConsent(new URL(target, window.location.origin).href)) {
      window.location.assign(target);
      return;
    }
    pushRoute(target
      ? inboxOpenHref(target, new URL(window.location.href))
      : activity.notification.pageId ? pageHref(activity.notification.pageId) : "/settings");
    closeForTarget();
  }

  const EmptyIcon = EMPTY_ICONS[state];
  const title = t(`updatesPanel:inbox.titles.${state}`);
  const groupHead = state !== "workspace" && !noTypes && !loading && groups.length ? t(`updatesPanel:inbox.${groups[0].section}`) : "";
  const panel = (
    <aside
      ref={panelRef}
      className={chrome.panel}
      style={{
        // Its start beside the sidebar's end, on the sidebar's side in either reading direction.
        ...(inline || sheet ? {} : { insetInlineStart: left, width }),
        ...(zIndex === undefined ? {} : { zIndex }),
      }}
      data-placement={placement}
      data-docked={docked ? "true" : undefined}
      data-closing={exiting ? "true" : undefined}
      data-inbox-panel
      aria-labelledby={titleId}
      onKeyDown={onPanelKeyDown}
    >
      {sheet ? <InboxPhoneBar closeRef={closeRef} onClose={onClose} unread={controller.snapshot.unreadCount > 0}
        workspaceIcon={workspaceIcon} workspaceName={workspaceName} /> : null}
      <div className={chrome.header}>
        {/* A phone's head line reads the first group's name, as the app's ("오늘", none while empty); the title stays for the panel's name. */}
        <h2 id={titleId} className={chrome.title}>{sheet ? <><span className={chrome.phoneTitle}>{title}</span>
          <span aria-hidden="true" data-inbox-group-head>{groupHead}</span></> : title}</h2>
        <div className={chrome.headerActions}>
          {pinned !== null && onPinnedChange ? (
            <button type="button" className={chrome.headerButton} data-inbox-pin aria-pressed={pinned}
              aria-label={t(pinned ? "updatesPanel:inbox.unpin" : "updatesPanel:inbox.pin")}
              title={t(pinned ? "updatesPanel:inbox.unpin" : "updatesPanel:inbox.pin")}
              onClick={() => onPinnedChange(!pinned)}>
              {pinned ? <PinSlashIcon size="regular" aria-hidden="true" /> : <PinIcon size="regular" aria-hidden="true" />}
            </button>
          ) : null}
          {/* A phone's goes back by the workspace's icon (InboxPhoneBar), and has no gear, as the app's. */}
          {wideTouch || sheet ? null : (
            <button ref={closeRef} type="button" className={chrome.headerButton} data-inbox-close
              aria-label={t("updatesPanel:inbox.close")} title={t("updatesPanel:inbox.close")} onClick={onClose}>
              <DoubleChevronLeft size="regular" aria-hidden="true" />
            </button>
          )}
          <button type="button" className={chrome.headerButton} data-inbox-filter
            data-filtered={filtered ? "true" : undefined} aria-haspopup="menu" aria-expanded={menu?.kind === "filter"}
            aria-label={t("updatesPanel:inbox.filter")} title={t("updatesPanel:inbox.filter")}
            onClick={(event) => setMenu(menu?.kind === "filter" ? null : { kind: "filter", anchor: event.currentTarget })}>
            {/* A wide touch screen's filter is ringed (InboxFilterCircleIcon); a phone's is the app's bare lines. */}
            {wideTouch ? <InboxFilterCircleIcon size="wide" aria-hidden="true" /> : <FilterIcon size="regular" aria-hidden="true" />}
          </button>
          {state === "archived" || state === "workspace" || noTypes || nothingListed ? null : (
            <button type="button" className={chrome.headerButton} data-inbox-more aria-haspopup="menu"
              aria-expanded={menu?.kind === "more"}
              aria-label={t("updatesPanel:inbox.more")} title={t("updatesPanel:inbox.more")}
              onClick={(event) => setMenu(menu?.kind === "more" ? null : { kind: "more", anchor: event.currentTarget })}>
              <DotsHorizontal size="regular" aria-hidden="true" />
            </button>
          )}
        </div>
      </div>

      <div className={`${chrome.list} nscroll`} data-inbox-list {...controller.listHold}
        aria-busy={(state === "workspace" ? workspaceActivity.loading : loading) || undefined}>
        {state === "workspace" ? <WorkspaceActivityFeed controller={workspaceActivity} pages={pages} actorId={session.user.id} now={now}
          onOpen={(item, href) => { pushRoute(href ?? pageHref(item.pageId)); closeForTarget(); }} /> : noTypes ? (
          <div className={styles.empty} role="status" data-inbox-no-types>
            <FilterIcon size="card" aria-hidden="true" />
            <span className={styles.emptyTitle}>{t("updatesPanel:inbox.noTypes.title")}</span>
            <span className={styles.emptyNote}>{t(`updatesPanel:inbox.noTypes.${state}`)}</span>
            <button type="button" className={styles.emptyAction} data-inbox-show-all-types onClick={showAllTypes}>
              {t("updatesPanel:inbox.noTypes.showAll")}
            </button>
          </div>
        ) : loading ? (
          <div className={styles.skeleton} aria-hidden="true">
            {[0, 1, 2, 3].map((index) => <div key={index} className={styles.skeletonRow}><span /><span /></div>)}
          </div>
        ) : visible.length === 0 && controller.unanswered ? (
          // A tab the server wasn't there to read says so, not that nothing came.
          <div className={styles.empty} role="status" data-read-unanswered>
            <span>{unansweredReadText()}</span>
          </div>
        ) : visible.length === 0 && sheet && state === "inbox" ? (
          <InboxPhoneEmpty title={t("updatesPanel:inbox.empty.inbox")} note={t("updatesPanel:inbox.phoneEmptyNote")} />
        ) : visible.length === 0 ? (
          <div className={styles.empty} role="status">
            <EmptyIcon size="card" aria-hidden="true" />
            <span>{t(`updatesPanel:inbox.empty.${EMPTY_WORDS[state]}`)}</span>
          </div>
        ) : groups.map((group, index) => (
          <section key={group.section} className={styles.section} aria-label={t(`updatesPanel:inbox.${group.section}`)}>
            {sheet && index === 0 ? null : <div className={styles.sectionLabel}>{t(`updatesPanel:inbox.${group.section}`)}</div>}
            <ul className={styles.sectionList}>
              {group.items.map((activity) => (
                <InboxRow key={activity.id} activity={activity} profiles={profiles} now={now} readerId={session.user.id}
                  readerName={session.user.name.trim() || session.user.email} workspaceId={workspaceId} workspaceIcon={workspaceIcon}
                  archived={state === "archived"} requests={requests} deadlines={deadlines} guestAsks={guestAsks} joins={joins}
                  closed={closedLines.has(activity.notification.id)}
                  onOpen={() => { if (!closedLines.has(activity.notification.id)) openActivity(activity); }}
                  pageSettingsOpen={pageMenu?.rowId === activity.id}
                  onPageSettings={(anchor) => setPageMenu({ anchor, rowId: activity.id, pageId: noticeNotifyPageId(activity.notification) })}
                  onMarkRead={() => void controller.markRead(activity.notification.id)}
                  onMarkUnread={() => void controller.markUnread(activity.notification.id)}
                  onArchive={() => void controller.archiveNotification(activity.notification.id)}
                  onUnarchive={() => void controller.unarchiveNotification(activity.notification.id)} />
              ))}
            </ul>
          </section>
        ))}
        {state !== "workspace" && !loading && controller.snapshot.hasMore ? (
          <div ref={moreRef} data-inbox-continuation aria-busy={controller.loadingMore || undefined}>
            <button type="button" className={styles.activityContinue} disabled={controller.loadingMore} onClick={() => void controller.loadMore()}>
              {t("updatesPanel:inbox.continue")}
            </button>
          </div>
        ) : null}
      </div>
      {sheet && phoneFoot ? <InboxPhoneFoot>{phoneFoot}</InboxPhoneFoot> : null}
      {menu?.kind === "filter" ? (
        <InboxFilterMenu anchor={menu.anchor} state={state} own={own} hidden={hidden} onState={setState}
          onToggleType={toggleType} onClose={() => setMenu(null)} />
      ) : null}
      {menu?.kind === "more" ? (
        <InboxMoreMenu anchor={menu.anchor} canMarkRead={controller.snapshot.unreadCount > 0}
          canArchive={controller.snapshot.items.length > 0} canArchiveRead={controller.canArchiveRead}
          onMarkAllRead={() => void controller.markAllRead()} onArchiveAll={() => void controller.archiveAll()}
          onArchiveRead={archiveRead}
          onClose={() => setMenu(null)} />
      ) : null}
      {!inline && onWidthChange ? <InboxResizeHandle width={width} onWidthChange={onWidthChange} onClose={onClose} /> : null}
      {pageMenu ? (
        <InboxPageNotifyMenu anchor={pageMenu.anchor} pageId={pageMenu.pageId} session={session}
          onClose={() => setPageMenu(null)} />
      ) : null}
    </aside>
  );

  if (inline) return panel;
  return createPortal(
    <>
      {layered && !sheet ? (
        // Over the page only: the sidebar stays in reach.
        <Backdrop under="menu" ref={shadeRef} className={chrome.backdrop}
          style={{ insetInlineStart: left, ...(zIndex === undefined ? {} : { zIndex: zIndex - 1 }) }} onClick={onClose} />
      ) : null}
      {panel}
    </>,
    document.body,
  );
}
