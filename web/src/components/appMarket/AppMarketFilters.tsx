import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { MARKET_FILTERS, type MarketFilters } from "./appMarketModel";
import css from "./AppMarket.module.css";
import panels from "./AppMarketPanels.module.css";

/**
 * The market's one filter button's panel, at the window's end: the category
 * of the shelf's apps, only apps with no external connections, the order,
 * and the catalogs they come from — with the way to manage the catalogs the
 * server trusts. A group the list can't tell is left out. The choices take
 * effect with "적용"; "초기화" puts back how the market opens.
 */
export function AppMarketFilters({ filters, categories, catalogs, updates, onManageCatalogs, onApply, onClose }: {
  filters: MarketFilters;
  categories: string[];
  catalogs: { id: string; name: string; builtin: boolean }[];
  updates: boolean;
  /** The trusted catalogs' list. */
  onManageCatalogs: () => void;
  onApply(filters: MarketFilters): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const [draft, setDraft] = useState(filters);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLElement>(null);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: panelRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: "first" });
  const set = (change: Partial<MarketFilters>) => setDraft((current) => ({ ...current, ...change }));
  const catalogName = (catalog: { name: string; builtin: boolean }) => (catalog.builtin ? t("apps.trust.builtin") : catalog.name);
  return createPortal(
    <div ref={overlayRef} className={panels.sheetLayer} style={{ zIndex }}>
      <Backdrop className={panels.sheetShade} onClick={onClose} />
      <section ref={panelRef} className={panels.sheet} role="dialog" aria-modal="true" aria-labelledby={titleId} data-market-filters>
        <header className={panels.sheetHead}>
          <h2 id={titleId}>{t("apps.market.filters.title")}</h2>
          <button type="button" className={css.iconButton} aria-label={t("common:actions.close")} onClick={onClose}>
            <span aria-hidden="true">×</span>
          </button>
        </header>
        <div className={panels.sheetBody}>
          {categories.length ? (
            <fieldset className={panels.group}>
              <legend>{t("apps.browse.categories")}</legend>
              <div className={panels.chips}>
                {["", ...categories].map((key) => (
                  <button key={key || "all"} type="button" className={panels.chip} aria-pressed={draft.category === key}
                    data-market-category={key || "all"} onClick={() => set({ category: key })}>
                    {key ? t(`apps.browse.category.${key}`, { defaultValue: key }) : t("apps.browse.all")}
                  </button>
                ))}
              </div>
            </fieldset>
          ) : null}
          <label className={panels.choice}>
            <input type="checkbox" checked={draft.noNetwork} onChange={(event) => set({ noNetwork: event.target.checked })} />
            {t("apps.browse.noNetworkOnly")}
          </label>
          {updates ? (
            <label className={panels.group}>
              <span className={panels.legend}>{t("apps.browse.sortLabel")}</span>
              <AppSelect value={draft.sort} onChange={(event) => set({ sort: event.target.value as MarketFilters["sort"] })} data-market-sort>
                <option value="name">{t("apps.browse.sort.name")}</option>
                <option value="updated">{t("apps.browse.sort.updated")}</option>
              </AppSelect>
            </label>
          ) : null}
          {catalogs.length ? (
            <fieldset className={panels.group}>
              <legend>{t("apps.market.filters.catalogs")}</legend>
              {catalogs.map((catalog) => (
                <label key={catalog.id} className={panels.choice}>
                  <input type="checkbox" checked={!draft.hiddenCatalogs.includes(catalog.id)} data-market-catalog-shown={catalog.id}
                    onChange={(event) => set({ hiddenCatalogs: event.target.checked ? draft.hiddenCatalogs.filter((id) => id !== catalog.id)
                      : [...draft.hiddenCatalogs, catalog.id] })} />
                  {catalogName(catalog)}
                </label>
              ))}
              <button type="button" className={panels.textLink} onClick={onManageCatalogs} data-market-manage-catalogs>{t("apps.market.menu.catalogs")}</button>
            </fieldset>
          ) : null}
        </div>
        <footer className={panels.sheetFoot}>
          <button type="button" className={css.secondaryButton} onClick={() => setDraft(MARKET_FILTERS)} data-market-filters-reset>
            {t("apps.market.filters.reset")}</button>
          <button type="button" className={css.primaryButton} onClick={() => onApply(draft)} data-market-filters-apply>
            {t("apps.market.filters.apply")}</button>
        </footer>
      </section>
    </div>,
    document.body,
  );
}
