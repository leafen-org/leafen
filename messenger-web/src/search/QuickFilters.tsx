// The filters under the search box, as Slack's: the place open now, what the
// reader sent, what they are in, with a link, threads alone — each turned on
// in the line at a press — and behind + the rest: their activity, the last
// seven days, and every modifier by its name, begun in the box to go on.
import { useState, type ReactNode } from "react";

import * as I from "../icons";
import type { Words } from "../words";
import { Under } from "../Under";
import { asks, turned, whenOf, withWhen, type Modifier } from "./query";
import { ModifierMark } from "./Token";

export function QuickFilters(props: { t: Words; line: string; here?: { value: string; label: string }; onLine: (line: string) => void; onBegin: (modifier: Modifier) => void }) {
  const { t, line } = props;
  const [more, setMore] = useState(false);
  const chip = (modifier: Modifier, value: string, mark: ReactNode, words: string) => (
    <button type="button" className="m-search-chip" aria-pressed={asks(line, modifier, value)} onClick={() => props.onLine(turned(line, modifier, value))}>
      {mark} {words}
    </button>
  );
  const week = whenOf(line) === "days7";
  const quick = (on: boolean, mark: ReactNode, words: string, next: () => string) => (
    <button type="button" role="menuitemcheckbox" aria-checked={on} onClick={() => (setMore(false), props.onLine(next()))}>
      {mark}
      <span>{words}</span>
    </button>
  );
  const begins: [Modifier, string][] = [
    ["from", t("searchFromOthers")], ["with", t("searchWithOthers")], ["in", t("searchInChannels")], ["has", t("searchHas")], ["is", t("searchIs")],
    ["type", t("searchKinds")], ["hasmy", t("searchMyReactions")], ["before", t("searchBefore")], ["after", t("searchAfter")], ["on", t("searchOn")],
  ];
  return (
    <div className="m-search-chips" onMouseDown={(event) => event.preventDefault()}>
      {props.here && chip("in", props.here.value, <I.Hash size={14} />, props.here.label)}
      {chip("from", "me", <I.Person size={14} />, t("searchFromMe"))}
      {chip("with", "me", <I.Person size={14} />, t("withMe"))}
      {chip("has", "link", <I.LinkIcon size={14} />, t("hasLink"))}
      {chip("is", "thread", <I.Thread size={14} />, t("threadsOnly"))}
      <span className="m-menu-holder">
        <button type="button" className="m-search-chip m-search-more-chip" aria-label={t("searchMoreFilters")} aria-haspopup="menu" aria-expanded={more} onClick={() => setMore(!more)}><I.Plus size={14} /></button>
        {more && (
          <Under label={t("searchMoreFilters")} onClose={() => setMore(false)}>
            <div className="m-search-menu">
            <div className="m-quick-head">{t("searchQuickFilters")}</div>
            {quick(asks(line, "in", "activity"), <I.Bell size={16} />, t("searchInActivity"), () => turned(line, "in", "activity"))}
            {quick(week, <I.Calendar size={16} />, t("last7Days"), () => withWhen(line, week ? "" : "days7"))}
            <div className="m-menu-line" role="separator" />
            <div className="m-quick-head">{t("searchMoreOptions")}</div>
            {begins.map(([modifier, words]) => (
              <button key={modifier} type="button" role="menuitem" onClick={() => (setMore(false), props.onBegin(modifier))}>
                <ModifierMark modifier={modifier} size={16} />
                <span>{words}</span>
                <span className="m-menu-hint">{modifier}:</span>
              </button>
            ))}
            </div>
          </Under>
        )}
      </span>
    </div>
  );
}
