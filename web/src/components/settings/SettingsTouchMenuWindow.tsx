import { Fragment, useRef } from "react";
import { DatabaseTouchMenuWindow } from "@/components/database/DatabaseTouchMenuWindow";
import type { SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";
import { useOverlayLayer } from "@/lib/overlayLayer";
import styles from "./WorkspaceMemberRoleMenu.module.css";

/**
 * A settings menu on a touch screen wider than a phone, in the shape of a
 * workspace member's role choice there: not a menu under the button
 * but the window in the screen's middle the touch screen's lists open in
 * (DatabaseTouchMenuWindow) — its title over a line with its blue "완료",
 * then the computer's rows of a mark, a name and what it does, the current
 * one ticked at its end, a removing one red. It takes the computer menu's
 * rows (SidebarActionMenu), as the phone's whole screen does
 * (SettingsPhoneMenuScreen); a pressed row closes it before it runs. A row
 * set apart there has the computer menu's line over it; one opening a
 * further window (`next`) shows what is chosen there, not a tick; a `note`
 * is a small grey tag after a row's name.
 */
export function SettingsTouchMenuWindow({ title, label, rows, current, close, data }: {
  title: string;
  label?: string;
  rows: SidebarMenuRow[];
  /** The row ticked as the one chosen now; with it the other rows but the red ones are its choices. */
  current?: string;
  close(): void;
  data?: Record<`data-${string}`, string | undefined>;
}) {
  const windowRef = useRef<HTMLDivElement>(null);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: windowRef, onEscape: close });
  return (
    <DatabaseTouchMenuWindow title={title} label={label ?? title} menuRef={windowRef} layer={zIndex}
      shadeLayer={zIndex === undefined ? undefined : zIndex - 1} onClose={close} data={data}>
      <div className={`${styles.menu} ${styles.windowList}`} role="menu" aria-label={label ?? title}>
        {rows.map((row, at) => {
          const choice = current !== undefined ? !row.danger && !row.next : row.checked !== undefined;
          const ticked = row.checked === true || (current !== undefined && row.key === current);
          const off = row.disabled || !row.run;
          const name = row.note ? <span className={styles.noted}>{row.label}<span className={styles.note}>{row.note}</span></span> : <span>{row.label}</span>;
          return <Fragment key={row.key}>
            {row.separatorBefore && at > 0 ? <div role="separator" className={styles.separator} /> : null}
            <button type="button" role={choice ? "menuitemradio" : "menuitem"} aria-checked={choice ? ticked : undefined}
              data-native-menu-item="" data-danger={row.danger ? "true" : undefined} aria-disabled={off ? "true" : undefined}
              title={off ? row.title : undefined} {...row.data}
              onClick={() => { if (off) return; close(); row.run?.(); }}>
              {row.icon}
              {row.description ? <span className={styles.text}>{name}<span>{row.description}</span></span> : name}
              {row.value ? <span className={styles.value}>{row.value}</span> : null}
            </button>
          </Fragment>;
        })}
      </div>
    </DatabaseTouchMenuWindow>
  );
}
