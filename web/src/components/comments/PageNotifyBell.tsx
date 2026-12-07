import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { ReadFailed } from "@/components/ReadFailed";
import { Bell, CheckIcon, ChevronDown } from "@/icons/leafen";
import type { DatabaseRowNotificationLevel } from "@/notificationSettingsApi";
import type { Session } from "@/types";
import styles from "./PageDiscussions.module.css";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { usePopoverAppear } from "@/lib/popoverAppear";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { notifyLevelHintKey, notifyLevelLabelKey, PAGE_NOTIFY_LEVELS } from "./notifyLevelWords";

/**
 * The bell beside a page's discussions, as Notion's "페이지 알림 설정" (seen
 * 2026-09-30): the page's comments reach the person all of them, or only
 * replies and mentions. The page menu's "알림 받기" sets the same preference.
 * A database row's page offers its row's levels, each checked as its row
 * menu's — all updates, all comments or a task's important updates (each of
 * those two with what it hears under it), and replies and @mentions — as
 * Notion's bell on a row's page does (seen 2026-12-05 in Chrome at 1440, a
 * plain database's row and a task database's).
 * A touch screen's page updates show it as a field naming the choice, its
 * menu across the field's width just under it (`field`, Notion's, measured
 * 2026-11-15 at 402pt: 28px rows of 14px words in its 4px-padded menu).
 */
export function PageNotifyBell({ pageId, session, onFailure, field }: {
  pageId: string;
  session: Session;
  onFailure?: (message: string) => void;
  /** Drawn as a field with the choice in it, its label's id naming it. */
  field?: { labelledBy: string; className: string; menuClassName: string };
}) {
  const { t } = useTranslation(["commentsPanel", "rowMenu"]);
  const [open, setOpen] = useState(false);
  const [level, setLevel] = useState<DatabaseRowNotificationLevel | null>(null);
  const [levels, setLevels] = useState<readonly DatabaseRowNotificationLevel[]>(PAGE_NOTIFY_LEVELS);
  const [readFailed, setReadFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const host = useRef<HTMLSpanElement>(null);
  const bell = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open && !field) return;
    const controller = new AbortController();
    setReadFailed(false);
    void api.readPageNotificationPreference<DatabaseRowNotificationLevel>(session, pageId, controller.signal).then((preference) => {
      if (controller.signal.aborted) return;
      setLevel(preference.level);
      setLevels(preference.levels ?? PAGE_NOTIFY_LEVELS);
    }).catch(() => { if (!controller.signal.aborted) setReadFailed(true); });
    return () => controller.abort();
  }, [attempt, open, pageId, session, field]);

  const menuRef = useRef<HTMLDivElement>(null);
  usePopoverAppear(open, menuRef, () => host.current);
  // Under the bell, its end on the bell's, placed in the window rather than in
  // the scrolling popover or panel that holds the bell, whose foot cut a row's
  // longer menu off (DiscussionFilterMenu's way); a field's menu hangs under it.
  const placement = usePopoverPlacement(menuRef, open && !field && bell.current
    ? (size, viewport) => placeAround(popoverRectOf(bell.current)!, size, viewport, { gap: 4, align: "end" }) : null,
  [open, levels], undefined, false);
  const { zIndex, onKeyDown } = useOverlayLayer(open, { kind: "menu", ref: menuRef, onEscape: () => setOpen(false),
    onOutsidePress: () => setOpen(false), inside: () => [host.current] });
  const menu = useNativeMenu({ items: [...levels], open, menuRef, label: t("commentsPanel:discussions.notifications"),
    keyOf: item => item, textOf: item => t(notifyLevelLabelKey(item)),
    disabledKeys: level ? [] : [...levels], firstKey: level ?? undefined, onAction: next => { void choose(next); } });

  async function choose(next: DatabaseRowNotificationLevel) {
    setOpen(false);
    if (next === level) return;
    try {
      const saved = await api.savePageNotificationPreference(session, pageId, next);
      setLevel(saved.level);
      if (saved.levels) setLevels(saved.levels);
    } catch (error) {
      onFailure?.(heldRefusalReason(error) || t("rowMenu:toast.couldntUpdateNotifications"));
    }
  }

  return (
    <span ref={host} className={styles.menuHost} data-field={field ? "true" : undefined}>
      {field ? (
        <button type="button" className={field.className} aria-haspopup="menu" aria-expanded={open} aria-labelledby={field.labelledBy}
          data-page-notify-field onClick={() => setOpen((current) => !current)}>
          <Bell size="small" aria-hidden="true" />
          <span>{level ? t(notifyLevelLabelKey(level)) : ""}</span>
          <ChevronDown size="small" aria-hidden="true" />
        </button>
      ) : (
        <button ref={bell} type="button" className={styles.iconButton} aria-haspopup="menu" aria-expanded={open}
          aria-label={t("commentsPanel:discussions.notifications")} title={t("commentsPanel:discussions.notifications")}
          data-page-notify-bell onClick={() => setOpen((current) => !current)}>
          <Bell size="regular" aria-hidden="true" />
        </button>
      )}
      {open ? (
        <div {...menu.menuProps} ref={menuRef} className={`${styles.menu} ${field?.menuClassName ?? ""}`}
          style={field ? { zIndex } : { ...popoverPlacementStyle(placement), position: "fixed", zIndex }}
          data-row-levels={!field && levels !== PAGE_NOTIFY_LEVELS ? "" : undefined}
          onKeyDown={event => { menu.menuProps.onKeyDown?.(event); onKeyDown(event); }}>
          {field ? null : <div className={styles.menuLabel}>{t("commentsPanel:discussions.notifications")}</div>}
          {readFailed && !level ? (
            <div className={styles.menuLabel}>
              <ReadFailed message={t("rowMenu:notify.loadFailed")} onRetry={() => setAttempt((current) => current + 1)} />
            </div>
          ) : null}
          {levels.map((choice) => {
            const hint = notifyLevelHintKey(choice);
            return (
              <NativeMenuItem key={choice} itemKey={choice} state={menu.state} className={styles.menuItem}
                role="menuitemradio" aria-checked={level === choice} disabled={!level}>{({ labelProps }) => <>
                {hint ? (
                  <span className={styles.menuChoice}><span {...labelProps}>{t(notifyLevelLabelKey(choice))}</span><small>{t(hint)}</small></span>
                ) : <span {...labelProps}>{t(notifyLevelLabelKey(choice))}</span>}
                {level === choice ? <span className={styles.menuCheck} aria-hidden="true"><CheckIcon size="small" /></span> : null}
              </>}</NativeMenuItem>
            );
          })}
        </div>
      ) : null}
    </span>
  );
}
