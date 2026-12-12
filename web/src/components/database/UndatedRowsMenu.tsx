import { useEffect, useRef, useState, type RefCallback } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { keyCameLast } from "@/lib/lastPress";
import { cappedCountOptions } from "@/lib/countCap";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { layerOpenOver, onLayersChanged } from "@/lib/overlayLayer";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { usePageNames } from "@/lib/pageNames";
import type { Page } from "@/lib/types";
import { PageIconGlyph } from "../page/PageIcon";
import { RowTitleText } from "./RichTextCellText";
import styles from "./UndatedRowsMenu.module.css";

type UndatedRowsMenuProps = {
  rows: readonly Page[]; readOnly: boolean; timeline?: boolean; place?: boolean;
  /** One who can read the rows but not change them, who has no "날짜 없음" at all. */
  reader?: boolean;
  onAssignToday(row: Page): void; onOpen(rowId: string): void;
  rowRef?(rowId: string): RefCallback<HTMLElement>;
};

/** Both date views use their existing authorized row projection and date writer.
 * A map lists its rows with no place the same way, each opening its page, as
 * "위치 없음(N개)" (320px at the button's left).
 * With none it is nothing, its menu not made: made for none, a timeline's view
 * tab's press built it before its first paint. A phone's date views draw no "날짜
 * 없음": a phone's calendar and timeline toolbars hold the view's picker, search,
 * "필터 및 정렬", settings and "+ ⌄"
 * alone, so the view's name is not cut. One who can only read a calendar or a
 * timeline has no "날짜 없음" either: its rows' dates are not theirs to give,
 * and the rows open from the view itself. */
export function UndatedRowsMenu(props: UndatedRowsMenuProps) {
  const { phone } = useSidebarLayout(true);
  if (props.reader || phone && !props.place) return null;
  return props.rows.length ? <RowsMenu {...props} /> : null;
}

function RowsMenu({ rows, readOnly, onAssignToday, onOpen, rowRef, timeline = false, place = false }: UndatedRowsMenuProps) {
  const pageNames = usePageNames();
  const { t } = useTranslation("databaseView");
  const [open, setOpen] = useState(false), [query, setQuery] = useState("");
  const trigger = useRef<HTMLButtonElement>(null), panel = useRef<HTMLDivElement>(null);
  const menuRef = useRef<HTMLDivElement>(null), search = useRef<HTMLInputElement>(null);
  const shown = rows.filter(row => pageNames.title(row).toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
  // A count past 99 reads "99+", as a group's count does (cappedCount): "위치 없음(99+개)", "날짜 없음(99+)".
  const label = t(place ? "placelessRows.heading" : "undatedRows.heading", cappedCountOptions(rows.length));
  // Escape after a press leaves the page's body focused with no ring, a typed letter landing nowhere (a
  // calendar's "날짜 없음(N)" pressed open). Opened from the keys, it gives its button the keys back, ringed.
  const openedByKey = useRef(false);
  // The row last opened from it, lit again as it shows once more.
  const opened = useRef<string | null>(null);
  function close(restore = false) { setOpen(false); setQuery(""); if (restore) trigger.current?.focus({ preventScroll: true }); }
  const menu = useNativeMenu<Page>({ items: shown, open, menuRef, focusOwnerRef: search, label,
    keyOf: row => row.id, textOf: row => pageNames.title(row), onClose: () => close(openedByKey.current),
    onAction: row => { if (place || readOnly || row.isLocked) { opened.current = row.id; onOpen(row.id); } else onAssignToday(row); } });
  const placement = usePopoverPlacement(panel, open ? (size, viewport) => placeAround(popoverRectOf(trigger.current)!, size, viewport,
    { gap: 4, align: "start", alignFallback: true, cap: viewport.height * 0.7 }) : null, [open], undefined,
    { kind: "menu", restoreFocus: false, onEscape: () => close(openedByKey.current), onOutsidePress: () => close(), inside: () => [trigger.current] });
  // A row opened from it opens over it and it stays open: it waits under that page, out of sight, and shows again as
  // that page closes, the rows still there to go on with and the one opened lit.
  const [covered, setCovered] = useState(false);
  useEffect(() => {
    if (!open) return;
    const check = () => {
      const over = Boolean(panel.current && layerOpenOver(panel.current));
      setCovered(over);
      if (over || !opened.current) return;
      const rows = menu.state.selectionManager;
      rows.setFocused(true); rows.setFocusedKey(opened.current); opened.current = null;
    };
    check();
    const stop = onLayersChanged(check);
    return () => { stop(); setCovered(false); };
  }, [open]);
  const searchLabel = t(place ? "placelessRows.search" : "undatedRows.search");
  // Every row shows its page's icon (an empty page's blank sheet) and an "열기" that is always there, in a
  // 320px panel from the button's start, the calendar's and the timeline's "날짜 없음(N)" alike, as tall as its rows
  // up to seven tenths of the window, the rows scrolling under its search.
  const popup = open && <div ref={panel} className={styles.panel} style={{ position: "fixed", width: 320, ...popoverPlacementStyle(placement), ...covered ? { visibility: "hidden" } : {} }}>
    <div className={styles.search}><input {...menu.ownerProps} ref={search} value={query} aria-label={searchLabel} placeholder={searchLabel}
      onChange={event => setQuery(event.currentTarget.value)} /></div>
    <div className={styles.list}>{!readOnly && !place && <p>{t(timeline ? "undatedRows.timelineHint" : "undatedRows.hint")}</p>}
    <div {...menu.menuProps} ref={menuRef} className={styles.rows}>{shown.map(row => <div key={row.id}
      ref={rowRef?.(row.id)} className={place ? styles.row : `${styles.row} ${styles.withOpen}`} data-undated-row={row.id}>
      <NativeMenuItem itemKey={row.id} state={menu.state} className={styles.item}>
        {() => <><span className={styles.icon} aria-hidden="true"><PageIconGlyph emojiBox={20} page={{ icon: row.icon ?? "", iconType: row.iconType, workspaceId: row.workspaceId,
            kind: row.kind, notionIcon: row.notionIcon, hasContent: row.hasContent }} size={18} /></span>
          <RowTitleText row={row} title={pageNames.title(row)} /></>}
      </NativeMenuItem>
      {place ? null : <button type="button" className={styles.open} onKeyDown={event => event.stopPropagation()}
        aria-label={t("undatedRows.openPage", { title: pageNames.title(row) })}
        onClick={event => { event.stopPropagation(); opened.current = row.id; onOpen(row.id); }}>{t("undatedRows.open")}</button>}
    </div>)}</div></div>
  </div>;
  return <><button ref={trigger} type="button" className={styles.trigger} aria-haspopup="menu" aria-expanded={open}
    onClick={() => { if (open) close(); else { openedByKey.current = keyCameLast(); setOpen(true); } }}>{label}</button>
    {popup && createPortal(popup, document.body)}</>;
}
