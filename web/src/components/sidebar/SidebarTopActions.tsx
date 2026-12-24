import { useRef, useState, type ReactNode, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ComposeIcon, FileBlank, Home, MailIcon, MenuIcon, TableIcon } from "@/icons/leafen";
import { shortcutCompactLabel } from "@/lib/keyboardShortcuts";
import { SidebarActionMenu, type SidebarMenuRow } from "./SidebarActionMenu";
import { styles } from "./sidebarStyles";
import badge from "../CountBadge.module.css";
import { cappedCount } from "@/lib/countCap";

const SIDEBAR_TOP_ICON_SIZE = "regular";

/** What "새로" makes, each for those who may. */
export type SidebarNewChoices = {
  creating: boolean;
  onPage?: () => void;
  onDatabase?: () => void;
  /** A guest who may ask to become a member: "새로" opens no menu but the
   * window that asks, its mark dimmed. */
  onAsk?: () => void;
};

/** The rows "새로" offers: a new page and database, those the reader may make. */
function sidebarNewRows(t: (key: string) => string, choices: SidebarNewChoices, close: (restoreFocus?: boolean) => void): SidebarMenuRow[] {
  const row = (key: string, label: string, icon: ReactNode, run?: () => void): SidebarMenuRow[] => (run ? [{
    key, label, icon, data: { "data-sidebar-new-choice": key }, run: () => { close(false); run(); },
  }] : []);
  return [
    ...row("page", t("newMenuPage"), <FileBlank size="regular" aria-hidden="true" />, choices.onPage),
    ...row("database", t("newMenuDatabase"), <TableIcon size="regular" aria-hidden="true" />, choices.onDatabase),
  ];
}

/**
 * "새로" and its menu, opened from a button the caller draws, which takes
 * `name`. At the sidebar's top it is 180px, 6px left of the button, its
 * first row "페이지" lit as it opens however it was opened, so Enter makes a
 * page and ↓ goes to the next.
 */
export function useSidebarNewMenu(button: RefObject<HTMLButtonElement | null>, choices: SidebarNewChoices | undefined,
  place: { width: number; shift: number; highlightFirst?: boolean } = { width: 200, shift: 0 }) {
  const { t } = useTranslation("sidebar");
  const [open, setOpen] = useState(false);
  // Put away without a choice, the button takes the focus back.
  function close(restoreFocus = true) {
    setOpen(false);
    if (restoreFocus) window.requestAnimationFrame(() => button.current?.focus({ preventScroll: true }));
  }
  const ask = choices?.onAsk;
  const rows = choices && !ask ? sidebarNewRows(t, choices, close) : [];
  const menu = open && rows.length ? createPortal(<SidebarActionMenu button={button} label={t("newMenu")} width={place.width}
    shift={place.shift} highlightFirst={place.highlightFirst} close={close} rows={rows} />, document.body) : null;
  // The button is named "새 페이지" (its tip "신규..."), and only its menu "새로 만들기": a database's
  // "새로 만들기" beside it is another button, which one asked by name must not take for this — on a phone's "+" and
  // page foot too.
  const name = choices?.creating ? t("creating") : t("newPage");
  return {
    name, open, shown: rows.length > 0 || Boolean(ask), asks: Boolean(ask),
    // The button's popup: its menu, or the asking window.
    popup: ask ? "dialog" as const : "menu" as const,
    toggle: () => (ask ? ask() : open ? close() : setOpen(true)), menu,
  };
}

/**
 * The top of the sidebar: the sidebar's close on the left, the inbox with
 * its unread count and "새로" (a new page or database) on the right of a 28px
 * row, a search field with its keys under them, and home, the one list. The
 * workspace switcher is at the foot. A phone's drawer keeps the
 * switcher at its top, and search, home, the inbox and "새로" in its bottom
 * bar.
 */
export function SidebarTopActions({
  switcher,
  phone,
  homeActive,
  inboxActive,
  inboxDisabled,
  inboxUnread,
  newChoices,
  onOpenHome,
  onOpenInbox,
  onOpenSearch,
  onToggle,
}: {
  /** The workspace switcher, which heads a phone's drawer. */
  switcher: ReactNode;
  phone: boolean;
  homeActive: boolean;
  inboxActive: boolean;
  /**
   * Only with no workspace at all, on a server that gives no inbox without one. While the workspace is still read as a page starts the inbox shows as it
   * will, never dimmed, and a press then opens it once the workspace comes (useSidebarInbox); dimmed till then, it lit up about 1.5 s into each start.
   */
  inboxDisabled: boolean;
  /** How many notifications are unread; the inbox's row counts them. */
  inboxUnread: number;
  newChoices?: SidebarNewChoices;
  onOpenHome?: () => void;
  onOpenInbox: () => void;
  onOpenSearch: () => void;
  onToggle: () => void;
}) {
  const { t } = useTranslation("sidebar");
  const newButton = useRef<HTMLButtonElement>(null);
  const newMenu = useSidebarNewMenu(newButton, newChoices, { width: 180, shift: 6, highlightFirst: true });
  const inboxLabel = inboxUnread > 0 ? t("inboxUnreadCount", { count: inboxUnread }) : t("inbox");
  return (
    <div className={styles.topArea} data-sidebar-top data-top-rows={phone || onOpenHome ? undefined : "none"}>
      <nav className={styles.headerRow} aria-label={t("workspaceActions")} data-sidebar-top-actions>
        {phone ? switcher : <button
          type="button"
          className={styles.headerIcon}
          data-sidebar-collapse-action
          onClick={onToggle}
          aria-label={t("closeSidebar")}
          title={t("closeSidebar")}
          data-tip-keys={shortcutCompactLabel("toggleSidebar")}
        >
          <MenuIcon size={SIDEBAR_TOP_ICON_SIZE} aria-hidden="true" />
        </button>}
        {phone ? null : <span className={styles.headerSpacer} />}
        {phone ? null : (
          <button type="button" className={styles.headerIcon} data-sidebar-icon-action data-sidebar-top-row="inbox"
            data-active={inboxActive ? "true" : undefined} aria-pressed={inboxActive} data-unread={inboxUnread > 0 ? "true" : undefined}
            disabled={inboxDisabled} onClick={onOpenInbox} aria-label={inboxLabel} title={t("inbox")}
            data-tip-keys={shortcutCompactLabel("openInbox")}>
            <MailIcon size={SIDEBAR_TOP_ICON_SIZE} aria-hidden="true" />
            {inboxUnread > 0 ? (
              <span className={styles.inboxUnreadBadge} data-inbox-badge aria-hidden="true">
                <span className={badge.digits}>{cappedCount(inboxUnread)}</span>
              </span>
            ) : null}
          </button>
        )}
        {!phone && newMenu.shown ? (
          <button ref={newButton} type="button" className={styles.headerIcon} data-sidebar-new-page disabled={newChoices?.creating}
            data-asks={newMenu.asks ? "true" : undefined} aria-haspopup={newMenu.popup}
            aria-expanded={newMenu.asks ? undefined : newMenu.open} onClick={newMenu.toggle} aria-label={newMenu.name}
            title={newChoices?.creating ? newMenu.name : t("newMenuTip")}>
            <ComposeIcon size={SIDEBAR_TOP_ICON_SIZE} aria-hidden="true" />
          </button>
        ) : null}
        {newMenu.menu}
      </nav>
      {phone ? null : (
        <button type="button" className={styles.searchField} data-sidebar-search data-sidebar-top-row="search" onClick={onOpenSearch}
          aria-label={t("quickFind")}>
          <span>{t("searchField")}</span>
          <kbd aria-hidden="true">{shortcutCompactLabel("quickFind")}</kbd>
        </button>
      )}
      {phone || !onOpenHome ? null : (
        <div className={styles.topRows} data-sidebar-top-rows>
          <button type="button" className={styles.topRow} data-sidebar-top-row="home" data-active={homeActive ? "true" : undefined}
            aria-current={homeActive ? "page" : undefined} onClick={onOpenHome}>
            <Home size="regular" aria-hidden="true" />
            <span>{t("home")}</span>
          </button>
        </div>
      )}
    </div>
  );
}
