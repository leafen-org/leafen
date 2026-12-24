// The offers under a modifier as it is typed in the search box (named.tsx),
// begun where the modifier is: ↑ and ↓ go through them, Enter or Tab takes
// one; for a day, a month to pick it on.
import { useEffect, useRef } from "react";

import { MonthPicker } from "../Calendar";
import type { Words } from "../words";
import type { Offer } from "./named";
import { dayOf } from "./query";
import { noted } from "../namesSaid";

export function Offers(props: { t: Words; language: string; start: number; offers: Offer[] | undefined; chosen: number; onHover: (at: number) => void; onTake: (value: string) => void }) {
  const { t, offers, chosen } = props;
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    list.current?.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" });
  }, [chosen]);
  return (
    // A press here leaves the writing where it is.
    <div className={`m-search-offers${offers ? "" : " m-search-days"}`} style={{ insetInlineStart: props.start }} onMouseDown={(event) => event.preventDefault()}>
      {!offers ? (
        <MonthPicker t={t} language={props.language} value={new Date()} onPick={(day) => props.onTake(dayOf(day))} />
      ) : offers.length === 0 ? (
        <p className="m-empty">{t("searchNoOffer")}</p>
      ) : (
        <div ref={list} id="m-search-offers" role="listbox" aria-label={t("searchSuggestions")}>
          {offers.map((offer, at) => (
            <div key={offer.value} id={`m-offer-${at}`} role="option" aria-selected={at === chosen} className="m-quick-row" onMouseEnter={() => props.onHover(at)} onClick={() => props.onTake(offer.value)}>
              <span className="m-quick-icon">{offer.mark}</span>
              <span className="m-quick-name">{offer.label}{offer.me && noted("", t("meWord"))}{offer.also && <span className="m-suggest-dim"> {offer.also}</span>}</span>
              {at === chosen && <kbd className="m-quick-enter">Enter</kbd>}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
