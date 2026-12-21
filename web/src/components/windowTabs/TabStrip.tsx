import { useCallback, useEffect, useImperativeHandle, useLayoutEffect, useMemo, useRef, useSyncExternalStore, type CSSProperties, type KeyboardEvent, type Ref } from "react";
import { useTranslation } from "react-i18next";
import { ChevronDown, Home } from "@/icons/leafen";
import { Plus } from "@/icons/leafen/plusIcon";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { stripGrounds } from "@/lib/windowTabs/grounds";
import { ownWords } from "@/lib/textDirection";
import { tabMenuLines, type TabKeys, type TabMenuDoes, type TabMenuLine } from "@/lib/windowTabs/menuLines";
import { addTab, closesByPress, closeTab, duplicateTab, HOME, isStartTab, othersOf, pinTab, reopenTab, shownTab, showTab, type WindowTab, type WindowTabs } from "@/lib/windowTabs/tabs";
import { asksBeforeClosing, type TabAsks } from "../../../../shared-web/src/tabState";
import { TabIcon } from "./TabIcon";
import { TabItem, type TabPresses } from "./TabItem";
import { useTabDrag } from "./useTabDrag";
import { useTabGrip, type TabGrip } from "./useTabGrip";
import css from "./TabStrip.module.css";

/** What is asked before a tab closes: what it would end, or lose. */
export type ClosingAsks = TabAsks | "unsaved";

// A page that takes longer than this to say whether its tab may close has it shown, so the wait is seen where it is.
const SHOWN_AFTER_MS = 300;

/** Where the system puts the window's own buttons: a Mac's at the start of the row, elsewhere at its end. */
export type WindowButtons = "start" | "end";

/**
 * What opens over the tab's page, which the app's window draws: the row is a
 * web view of its own there, as tall as the row, and nothing of it reaches
 * over the page under it.
 */
export type TabOverlays = {
  /** The tab's menu, as the system draws one; null once it closed with nothing chosen. */
  menu(parts: readonly TabMenuLine[][], at: { x: number; y: number; opener: HTMLElement }): Promise<TabMenuDoes | null>;
  /** The window of every open tab, under the button; it shows a tab itself. */
  all(button: HTMLElement): void;
  /** Whether the person closes a tab that asks first. */
  ask(asks: ClosingAsks): Promise<boolean>;
};

const onTheme = (hear: () => void) => {
  const theme = new MutationObserver(hear);
  theme.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  return () => theme.disconnect();
};
const isDark = () => document.documentElement.getAttribute("data-theme") === "dark";

/**
 * The row of tabs across the top of the app's window, every app's together.
 * It draws the tabs it is given and says how they come to be (`change`); the
 * rules are lib/windowTabs', the pages the window's. It knows a tab by its
 * address, its name, its icon and what its page says of itself alone.
 */
export function TabStrip({ tabs, home = "", change, openOnWeb, mayClose, buttons, room, keys = {}, offline = false, overlays, presses: handle, grip }: {
  tabs: WindowTabs;
  /** The ground the window's own page under home has along its top, as it says it (lib/windowTabs/grounds.ts); "" till it does. */
  home?: string;
  change(next: WindowTabs): void;
  openOnWeb(tab: WindowTab): void;
  /** Whether closing a tab loses nothing, as its page says; "" where it doesn't answer. */
  mayClose?(id: string): Promise<"yes" | "no" | "">;
  buttons: WindowButtons;
  /** How much of the row the window's own buttons cover, where the window says. */
  room?: number;
  keys?: TabKeys;
  /** The computer is off the network: said in the row, beside the tabs, which go on. */
  offline?: boolean;
  overlays: TabOverlays;
  /** What a press does, for the keys the window hears itself. */
  presses?: Ref<Pick<TabPresses, "close">>;
  /** Tells the window where the tabs are, which take a press at once while it is behind others. */
  grip?(at: TabGrip): void;
}) {
  const { t } = useTranslation("windowTabs");
  // Home and the row of tabs after it, which alone goes past its room.
  const all = useRef<HTMLDivElement>(null);
  const row = useRef<HTMLDivElement>(null);
  const now = useRef({ tabs, change, openOnWeb, mayClose, overlays, keys });
  now.current = { tabs, change, openOnWeb, mayClose, overlays, keys };
  // Each change goes on from the one before it, drawn yet or not: several tabs closed at once are all closed.
  const put = useCallback((next: WindowTabs) => {
    now.current.tabs = next;
    now.current.change(next);
  }, []);

  // What to ask before a tab closes, if anything: a call it would end, files going up it would cut off, or, as its page
  // says, something of the person's it would lose. A page that takes a moment to say is shown meanwhile.
  const asksOf = useCallback(async (id: string): Promise<ClosingAsks | null> => {
    const tab = now.current.tabs.tabs.find((one) => one.id === id);
    if (!tab || isStartTab(tab)) return null;
    const asks = asksBeforeClosing(tab.state);
    if (asks || tab.resting || !now.current.mayClose) return asks;
    return await now.current.mayClose(id).catch(() => "") === "no" ? "unsaved" : null;
  }, []);

  // Closes a tab, asked first, over its own page, only where something would go with it.
  const closing = useRef(new Set<string>());
  const close = useCallback(async (id: string): Promise<boolean> => {
    if (closing.current.has(id)) return false;
    closing.current.add(id);
    const seen = window.setTimeout(() => put(showTab(now.current.tabs, id)), SHOWN_AFTER_MS);
    try {
      const asks = await asksOf(id);
      window.clearTimeout(seen);
      if (asks) {
        put(showTab(now.current.tabs, id));
        if (!(await now.current.overlays.ask(asks))) return false;
      }
      put(closeTab(now.current.tabs, id));
      return true;
    } finally {
      window.clearTimeout(seen);
      closing.current.delete(id);
    }
  }, [asksOf, put]);

  const show = useCallback((id: string) => put(showTab(now.current.tabs, id)), [put]);
  const { drag, hold } = useTabDrag(row, tabs, change, show);

  const run = useCallback((id: string, does: TabMenuDoes) => {
    const tab = now.current.tabs.tabs.find((one) => one.id === id);
    if (does === "reopen") put(reopenTab(now.current.tabs));
    else if (!tab) return;
    else if (does === "pin" || does === "unpin") put(pinTab(now.current.tabs, id, does === "pin"));
    else if (does === "duplicate") put(duplicateTab(now.current.tabs, id));
    else if (does === "openOnWeb") now.current.openOnWeb(tab);
    else if (does === "close") void close(id);
    else void (async () => {
      put(showTab(now.current.tabs, id));
      const others = await Promise.all(othersOf(now.current.tabs, id).map(async (one) => ({ id: one.id, asks: await asksOf(one.id) })));
      // The quiet ones go at once; then each that asks, until the person keeps one.
      for (const other of others.filter((one) => !one.asks)) put(closeTab(now.current.tabs, other.id));
      for (const other of others.filter((one) => one.asks)) if (!await close(other.id)) break;
    })();
  }, [asksOf, close, put]);
  const openMenu = useCallback((id: string, at: { x: number; y: number; opener: HTMLElement }) => {
    const { overlays: over, tabs: open, keys: named } = now.current;
    const tab = open.tabs.find((one) => one.id === id);
    if (!tab) return;
    void over.menu(tabMenuLines(open, tab, named), at).then((does) => does && run(id, does));
  }, [run]);

  const presses = useMemo<TabPresses>(() => ({
    show, hold, menu: openMenu,
    close: (id) => {
      const tab = now.current.tabs.tabs.find((one) => one.id === id);
      if (tab && closesByPress(tab)) void close(id);
    },
    key: (id: string, event: KeyboardEvent<HTMLElement>) => {
      if (event.target !== event.currentTarget) return;
      const elements = [...(all.current?.querySelectorAll<HTMLElement>("[data-tab]") ?? [])];
      const forward = getComputedStyle(event.currentTarget).direction === "rtl" ? "ArrowLeft" : "ArrowRight";
      const by = event.key === forward ? 1 : event.key === "ArrowLeft" || event.key === "ArrowRight" ? -1 : 0;
      if (by) {
        event.preventDefault();
        elements[(elements.indexOf(event.currentTarget) + by + elements.length) % elements.length]?.focus();
      } else if (event.key === " " || fieldEnter(event)) {
        event.preventDefault();
        show(id);
      } else if (event.key === "Delete") {
        event.preventDefault();
        presses.close(id);
      }
    },
  }), [close, hold, openMenu, show]);

  useImperativeHandle(handle, () => ({ close: presses.close }), [presses]);

  useTabGrip(all, grip, `${buttons} ${room}`);
  // The tab shown stays in sight where the row goes past its room.
  useLayoutEffect(() => {
    row.current?.querySelector(`[data-tab="${CSS.escape(tabs.shown)}"]`)?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [tabs.shown, tabs.tabs.length]);
  // A wheel turned up and down goes along the row, which has no other way to.
  useEffect(() => {
    const element = row.current;
    const wheel = (event: WheelEvent) => {
      if (!element || element.scrollWidth <= element.clientWidth || Math.abs(event.deltaX) >= Math.abs(event.deltaY)) return;
      event.preventDefault();
      element.scrollLeft += event.deltaY;
    };
    element?.addEventListener("wheel", wheel, { passive: false });
    return () => element?.removeEventListener("wheel", wheel);
  }, []);

  const dragged = drag && tabs.tabs.find((tab) => tab.id === drag.id);
  const items = (dragged ? tabs.tabs.filter((tab) => tab !== dragged) : tabs.tabs)
    .map((tab) => <TabItem key={tab.id} tab={tab} shown={tab.id === tabs.shown} presses={presses} />);
  if (drag && dragged) {
    const at = drag.away ? tabs.tabs.indexOf(dragged) : drag.at;
    const pinned = drag.away ? dragged.pinned : drag.pinned;
    items.splice(at, 0, <div key="gap" className={css.gap} data-pinned={pinned || undefined} style={pinned ? undefined : { width: dragged.pinned ? undefined : drag.width }} />);
  }
  // Home goes on into the window's own page under it, as a tab into its page.
  const dark = useSyncExternalStore(onTheme, isDark);
  const grounds = stripGrounds(tabs.shown === HOME ? home : shownTab(tabs).ground, dark);
  return (
    <div className={css.strip} data-buttons={buttons} data-dragging={drag ? true : undefined} data-ground={grounds.rowDark ? "dark" : "light"} data-page={grounds.tabDark ? "dark" : "light"}
      style={{ ...(room === undefined ? {} : { "--strip-buttons": `${room}px` }), "--strip-ground": `rgb(${grounds.row})`, ...(grounds.tab ? { "--tab-ground": `rgb(${grounds.tab})` } : {}) } as CSSProperties}>
      <div ref={all} className={css.tabs} role="tablist" aria-label={t("tabs")}>
        <div className={css.home} role="tab" aria-selected={tabs.shown === HOME} aria-label={t("home")} title={t("home")} tabIndex={tabs.shown === HOME ? 0 : -1}
          data-tab={HOME} data-shown={tabs.shown === HOME || undefined} onPointerDown={(event) => { if (event.button === 0) show(HOME); }}
          onContextMenu={(event) => event.preventDefault()} onKeyDown={(event) => presses.key(HOME, event)}><Home aria-hidden="true" /></div>
        <div ref={row} className={css.row} role="presentation">{items}</div>
      </div>
      <button type="button" className={css.tool} aria-label={t("newTab")} title={t("newTab")} onClick={() => change(addTab(tabs))}><Plus aria-hidden="true" /></button>
      <span className={css.room}>{offline ? <span className={css.offline} role="status" title={t("offline")}>{t("offline")}</span> : null}</span>
      <button type="button" className={css.tool} aria-label={t("allTabs")} title={t("allTabs")} aria-haspopup="dialog"
        onClick={(event) => overlays.all(event.currentTarget)}>
        {tabs.tabs.length > 9 ? <span className={css.many}>{tabs.tabs.length}</span> : null}<ChevronDown aria-hidden="true" />
      </button>
      {drag && dragged ? (
        <div className={css.ghost} style={{ left: drag.x, top: drag.y, width: Math.max(drag.width, 120) }} aria-hidden="true">
          {dragged.icon ? <TabIcon className={css.icon} src={dragged.icon} /> : null}
          <span className={css.name} {...ownWords()}>{(isStartTab(dragged) ? "" : dragged.name) || t("newTab")}</span>
        </div>
      ) : null}
    </div>
  );
}
