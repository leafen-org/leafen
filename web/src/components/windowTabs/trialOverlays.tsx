import { useMemo, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { TabMenuDoes, TabMenuLine } from "@/lib/windowTabs/menuLines";
import type { WindowTabs } from "@/lib/windowTabs/tabs";
import { AllTabsList, type AllTabsProps } from "./AllTabsList";
import { TabMenu } from "./TabMenu";
import type { TabOverlays } from "./TabStrip";

// What the system draws over the tabs' pages in the app, drawn by the page
// the row is tried in (trial.tsx). The app's row takes none of it.

function AllTabs({ opener, ...all }: AllTabsProps & { opener: HTMLElement }) {
  const ref = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const under = popoverRectOf(opener);
  const placement = usePopoverPlacement(ref, under && ((size, viewport) => placeAround(under, size, viewport, { align: "end", gap: 4 })),
    [opener, all.tabs.tabs.length], undefined, { kind: "picker", onEscape: all.onClose, onOutsidePress: all.onClose, inside: () => [opener], initialFocus: input });
  return <AllTabsList {...all} list={ref} input={input} style={popoverPlacementStyle(placement)} />;
}

type Menu = { parts: readonly TabMenuLine[][]; at: { x: number; y: number; opener: HTMLElement }; chosen(does: TabMenuDoes | null): void };

/** The overlays, and what draws them where the page puts it. */
export function useTrialOverlays(tabs: WindowTabs, show: (id: string) => void): [TabOverlays, ReactNode] {
  const { t } = useTranslation("windowTabs");
  const [menu, setMenu] = useState<Menu | null>(null);
  const [all, setAll] = useState<HTMLElement | null>(null);
  const overlays = useMemo<TabOverlays>(() => ({
    menu: (parts, at) => new Promise((chosen) => setMenu({ parts, at, chosen })),
    all: (opener) => setAll((open) => (open ? null : opener)),
    ask: (asks) => confirmAction({
      message: t(`asks.${asks}.title`), detail: t(`asks.${asks}.detail`), confirmLabel: t(`asks.${asks}.close`), cancelLabel: t("asks.keep"), danger: "filled",
    }),
  }), [t]);
  const close = (does: TabMenuDoes | null) => {
    menu?.chosen(does);
    setMenu(null);
  };
  return [overlays, <>
    {menu ? <TabMenu name={t("tabs")} parts={menu.parts} at={menu.at} run={close} onClose={() => close(null)} /> : null}
    {all ? <AllTabs tabs={tabs} opener={all} onShow={show} onClose={() => setAll(null)} /> : null}
  </>];
}
