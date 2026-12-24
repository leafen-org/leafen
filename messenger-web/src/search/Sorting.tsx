// The order of a search's results: what they are sorted by, said in the line
// over them, its menu, and at the menu's foot the way to the order searches
// start in (환경설정 › 고급).
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import type { Word, Words } from "../words";
import { Dropping } from "./Filters";

export function Sorting<Order extends string>({ t, orders, order, onOrder, name }: {
  t: Words; orders: readonly (readonly [Order, Word])[]; order: Order; onOrder: (order: Order) => void; name?: string;
}) {
  const shown = t(orders.find(([one]) => one === order)?.[1] ?? orders[0]![1]);
  return (
    <div className="m-search-sort">
      {sentencePlaces({ order: <span className="m-search-sorts">
        <Dropping label={shown} called={t("searchSortedBy", { order: shown })} name={name} menu mark={null} on={false}>
          {(shut) => (
            <>
              {orders.map(([one, word]) => (
                <button key={one} type="button" role="menuitemradio" aria-checked={order === one} onClick={() => (shut(), onOrder(one))}>
                  <span className="m-menu-check">{order === one && <I.Check size={14} />}</span>
                  <span>{t(word)}</span>
                </button>
              ))}
              <div className="m-menu-line" role="separator" />
              <button type="button" role="menuitem" onClick={() => (shut(), broadcast({ type: "open_preferences", section: "advanced" }))}><span className="m-menu-check" /><span>{t("searchSortDefault")}</span></button>
            </>
          )}
        </Dropping>
      </span> }, (at) => t("searchSortedBy", at))}
    </div>
  );
}

/** How many were found, "1,000+" where the server stopped counting. */
export function Counted({ t, total, more }: { t: Words; total: number; more?: boolean }) {
  return total > 0 ? <p className="m-search-count">{t(more ? "resultsCountMore" : "resultsCount", { count: total })}</p> : null;
}

export function NoResults({ t }: { t: Words }) {
  return <div className="m-search-none"><strong>{t("searchNone")}</strong><p>{t("searchNoneHelp")}</p></div>;
}
