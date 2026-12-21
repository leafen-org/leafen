import type { TFunction } from "i18next";
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import type { WindowRow } from "@/lib/windowTabs/row";
import { addTab, HOME, reopenTab, showNumber, showTab, stepTab } from "@/lib/windowTabs/tabs";
import type { TabMenuDoes } from "@/lib/windowTabs/menuLines";
import type { TabsStart, WindowSide } from "@/lib/windowTabs/windowSide";
import { TabStrip, type ClosingAsks, type TabOverlays } from "./TabStrip";
import type { TabGrip } from "./useTabGrip";

const onNetwork = (hear: () => void) => {
  for (const type of ["online", "offline"]) window.addEventListener(type, hear);
  return () => ["online", "offline"].forEach((type) => window.removeEventListener(type, hear));
};

const wordsOf = (t: TFunction<"windowTabs">, asks: ClosingAsks | "ending") =>
  ({ title: t(`asks.${asks}.title`), detail: t(`asks.${asks}.detail`), yes: t(`asks.${asks}.close`), no: t("asks.keep") });

/** The row as the app's window has it: its keys heard by the window, and what opens over the tabs' pages drawn by it. */
export function WindowTabs({ row, start, side }: { row: WindowRow; start: TabsStart; side: WindowSide }) {
  const { t } = useTranslation("windowTabs");
  const tabs = useSyncExternalStore(row.follow, row.tabs);
  const offline = !useSyncExternalStore(onNetwork, () => navigator.onLine);
  const [room, setRoom] = useState({ buttons: start.buttons, room: start.room });
  const [home, setHome] = useState(start.home ?? "");
  const presses = useRef<{ close(id: string): void }>(null);
  useEffect(() => side.on("leafen:tabs-room", setRoom), [side]);
  useEffect(() => side.on("leafen:home-ground", setHome), [side]);
  useEffect(() => side.on("leafen:tab-key", (does) => {
    const now = row.tabs();
    if (does === "new") row.change(addTab(now));
    else if (does === "reopen") row.change(reopenTab(now));
    else if (does === "next" || does === "previous") row.change(stepTab(now, does === "next" ? 1 : -1));
    // Home isn't closed: with no tab beside it, the key is the window's, as it was before there were tabs.
    else if (does === "close") now.shown === HOME && !now.tabs.length ? void side.closeWindow() : presses.current?.close(now.shown);
    else if (/^[1-9]$/u.test(does)) row.change(showNumber(now, Number(does)));
  }), [row, side]);

  const overlays = useMemo<TabOverlays>(() => ({
    menu: async (parts, { x, y }) => {
      const does = await side.menu(parts.map((part) => part.map((line) => ({ does: line.does, words: t(line.does), keys: line.keys ?? "", off: line.off }))), x, y);
      return (does || null) as TabMenuDoes | null;
    },
    all: (button) => {
      const { right, bottom } = button.getBoundingClientRect();
      void side.all({ open: true, end: right, foot: bottom, tabs: JSON.stringify(row.tabs()) });
    },
    ask: (asks) => side.askClose(wordsOf(t, asks)),
  }), [row, side, t]);
  // The app asked to end asks about each tab that would lose something itself (desktop/window_tabs_end.go), over it.
  useEffect(() => void side.words(wordsOf(t, "ending")).catch(() => undefined), [side, t]);
  const grip = useCallback((at: TabGrip) => void side.grip(at).catch(() => undefined), [side]);
  useEffect(() => side.on("leafen:tabs-ending", (id) => {
    if (row.tabs().tabs.some((tab) => tab.id === id)) row.change(showTab(row.tabs(), id));
  }), [row, side]);
  return (
    <TabStrip tabs={tabs} home={home} change={row.change} openOnWeb={row.openOnWeb} mayClose={side.mayClose} buttons={room.buttons} room={room.room} keys={start.keys}
      offline={offline} overlays={overlays} presses={presses} grip={grip} />
  );
}
