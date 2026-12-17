import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { NativeTab, useNativeTabs } from "@/lib/nativeTabs";
import type { MarketDevice, MarketShelf } from "./appMarketModel";
import css from "./AppMarket.module.css";

const SHELVES: readonly MarketShelf[] = ["apps", "games"];
const DEVICES: readonly MarketDevice[] = ["desktop", "mobile"];

/**
 * The line under the market's head, always there on its list: the two
 * shelves, apps and games, as tabs; and at its end the device the list is
 * for — the one in use as the market opens — as two pressed-or-not buttons.
 */
export function AppMarketShelves({ shelf, device, onShelf, onDevice }: {
  shelf: MarketShelf;
  device: MarketDevice;
  onShelf(shelf: MarketShelf): void;
  onDevice(device: MarketDevice): void;
}) {
  const { t } = useTranslation("serverConsole");
  const listRef = useRef<HTMLDivElement>(null);
  const tabs = useNativeTabs<MarketShelf>({
    tabs: SHELVES.map((key) => ({ key, text: t(`apps.market.shelves.${key}`) })), selected: shelf, onSelect: onShelf,
    label: t("apps.market.shelves.label"), listRef,
  });
  return (
    <div className={css.shelves} data-market-shelves>
      <div {...tabs.tabListProps} ref={listRef} className={css.shelfTabs}>
        {SHELVES.map((key) => (
          <NativeTab key={key} state={tabs.state} tabKey={key} className={css.shelfTab} data-market-shelf={key}>{t(`apps.market.shelves.${key}`)}</NativeTab>
        ))}
      </div>
      <div className={css.devices} role="group" aria-label={t("apps.market.devices.label")}>
        {DEVICES.map((key) => (
          <button key={key} type="button" className={css.device} aria-pressed={device === key} onClick={() => onDevice(key)} data-market-device={key}>
            {t(`apps.market.devices.${key}`)}
          </button>
        ))}
      </div>
    </div>
  );
}
