import { memo, useEffect, useState, type KeyboardEvent, type MouseEvent, type PointerEvent } from "react";
import { useTranslation } from "react-i18next";
import { X } from "@/icons/leafen";
import { isStartTab, type WindowTab } from "@/lib/windowTabs/tabs";
import { callTime } from "@/lib/windowTabs/callTime";
import { ownWords } from "@/lib/textDirection";
import { TabIcon } from "./TabIcon";
import css from "./TabStrip.module.css";

/** What a press on a tab asks of the strip. */
export type TabPresses = {
  show(id: string): void;
  close(id: string): void;
  menu(id: string, at: { x: number; y: number; opener: HTMLElement }): void;
  /** A press that may become a drag. */
  hold(id: string, event: PointerEvent<HTMLElement>): void;
  key(id: string, event: KeyboardEvent<HTMLElement>): void;
};

/** How long the call has gone on, told anew each second. */
function CallTime({ since }: { since: number }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const tick = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(tick);
  }, []);
  return <span className={css.call}><span className={css.callDot} aria-hidden="true" />{callTime(now - since)}</span>;
}

/** What a tab's page says of itself, at the tab's end: the call it is in, else how much is unread, else that it still saves. */
function TabMark({ tab }: { tab: WindowTab }) {
  const { t } = useTranslation("windowTabs");
  const { unread, saving, callSince } = tab.state;
  if (callSince) return <CallTime since={callSince} />;
  if (unread) return <span className={css.unread} aria-label={t("unread", { count: unread })}>{unread > 99 ? "99+" : unread}</span>;
  return saving ? <span className={css.saving} role="img" aria-label={t("saving")} title={t("saving")} /> : null;
}

/**
 * One tab of the app window's row: the app's icon, the page's title and what
 * the page says of itself — nothing of which app it is. Pinned, or where the
 * row is full, it is its icon alone; the way to close it shows on the tab
 * shown and the one under the pointer, as long as there is room for it.
 */
export const TabItem = memo(function TabItem({ tab, shown, presses }: { tab: WindowTab; shown: boolean; presses: TabPresses }) {
  const { t } = useTranslation("windowTabs");
  // A tab whose page hasn't said its name yet is still a new one.
  const name = (isStartTab(tab) ? "" : tab.name) || t("newTab");
  const openMenu = (event: MouseEvent<HTMLElement>) => {
    event.preventDefault();
    presses.menu(tab.id, { x: event.clientX, y: event.clientY, opener: event.currentTarget });
  };
  return (
    <div className={css.tab} role="tab" aria-selected={shown} aria-label={tab.pinned ? t("pinnedName", { name }) : name} tabIndex={shown ? 0 : -1}
      data-tab={tab.id} data-shown={shown || undefined} data-pinned={tab.pinned || undefined} data-resting={tab.resting || undefined}
      title={name}
      onPointerDown={(event) => presses.hold(tab.id, event)}
      onAuxClick={(event) => { if (event.button === 1) presses.close(tab.id); }}
      onContextMenu={openMenu} onKeyDown={(event) => presses.key(tab.id, event)}>
      {tab.icon ? <TabIcon className={css.icon} src={tab.icon} /> : null}
      {tab.pinned ? null : <span className={css.name} {...ownWords()}>{name}</span>}
      <TabMark tab={tab} />
      {tab.pinned ? null : (
        <button type="button" className={css.close} tabIndex={-1} aria-label={t("closeName", { name })}
          onPointerDown={(event) => event.stopPropagation()} onClick={() => presses.close(tab.id)}>
          <X aria-hidden="true" />
        </button>
      )}
    </div>
  );
});
