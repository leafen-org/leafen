// 환경설정 › 홈, as Slack's: Home's dot for what waits unread, the sidebar's
// rows always shown (huddles, threads, saved, drafts and sent, directories),
// and how it is arranged — people's photos by their direct messages,
// private channels apart from public ones, people online first, muted
// channels hidden, a section's direct messages after its channels, what
// calls on the reader at a section's top; the Unreads row (UnreadsPage.tsx)
// off until shown; every section's filter and order at once; first, the
// suggestions a channel the sign-up made shows (ChannelWelcome.tsx). Slack's
// catch-up and agent sessions are Slack AI's or come with what shows them.
import type { ReactNode } from "react";

import * as I from "./icons";
import { setMyPref, useMyPref } from "./myPrefs";
import { FILTER_WORD, FILTERS, SORT_WORD, SORTS } from "./Sections";
import { useSections, type SectionChange } from "./useSections";
import type { Words } from "./words";

const ROWS = [
  ["huddles", "huddles", I.Headphones],
  ["threads", "threads", I.Thread],
  ["saved", "saved", I.Bookmark],
  ["drafts", "draftsSent", I.Send],
  ["directory", "directories", I.Directory],
] as const;

function Tick(o: { name: string; byDefault: boolean; words: ReactNode; marked?: boolean }) {
  const value = useMyPref(o.name);
  const on = value === "" ? o.byDefault : value === "true";
  return (
    <label className={`m-preferences-choice${o.marked ? " m-pref-marked" : ""}`}>
      <input type="checkbox" checked={on} onChange={() => void setMyPref(o.name, !on === o.byDefault ? "" : String(!on))} />
      <span>{o.words}</span>
    </label>
  );
}

/** How every section filters and sorts its conversations, set for all at
 * once as the sidebar's gear does ("섹션별 사용자 지정" when they differ) —
 * a few of the words not the gear's, as Slack's preferences say them. */
function FilterAndSort({ t }: { t: Words }) {
  const sx = useSections();
  const all = sx.sections.filter((one) => one.type !== "stars");
  const same = <K extends "filter" | "sort">(key: K) => (all.every((one) => one[key] === all[0]?.[key]) ? all[0]?.[key] : null);
  const apply = (change: SectionChange) => all.forEach((one) => void sx.update(one, change));
  const own = all.filter((one) => one.sort !== (same("sort") ?? "alphabetical")).length;
  const radio = (name: string, chosen: boolean, words: string, run: () => void, hint?: string) => (
    <label key={words} className="m-preferences-choice">
      <input type="radio" name={name} checked={chosen} onChange={run} />
      <span>{words}{hint && <><br /><span className="m-dim">{hint}</span></>}</span>
    </label>
  );
  return (
    <>
      <h3>{t("conversationsFilterBy")}</h3>
      {FILTERS.map((value) => radio("filter", same("filter") === value, t(value === "all" ? "prefFilterAll" : FILTER_WORD[value]), () => apply({ filter: value }), value === "active" ? t("prefActiveHint") : undefined))}
      <hr className="m-preferences-line" />
      <h3>{t("conversationsSortBy")}</h3>
      {SORTS.map((value) => radio("sort", same("sort") === value, t(value === "recent" ? "prefSortRecent" : SORT_WORD[value]), () => apply({ sort: value })))}
      {!same("sort") && own > 0 && <p className="m-dim"><em>{t("prefOwnSorts", { count: own })}</em></p>}
    </>
  );
}

export function HomePreferences({ t }: { t: Words }) {
  const hidden = useMyPref("sidebar_hide").split(",").filter(Boolean);
  // A language that hasn't the badge's place yet says the words alone.
  const [mentions, top] = t("prefMentionsTop", { count: "\u0000" }).split("\u0000");
  const show = (row: string, on: boolean) => void setMyPref("sidebar_hide", (on ? hidden.filter((one) => one !== row) : [...hidden, row]).join(","));
  return (
    <section className="m-pref-home">
      <h3>{t("homeChannelOrg")}</h3>
      <Tick name="channel_suggestions" byDefault words={t("homeChannelSuggestions")} />
      <hr className="m-preferences-line" />
      <h3>{t("prefActivityShown")}</h3>
      <Tick name="home_dot" byDefault marked words={<><span className="m-pref-dotted"><I.Home size={16} /></span> {t("prefHomeDot")}</>} />
      <hr className="m-preferences-line" />
      <h3>{t("prefAlwaysShow")}</h3>
      <Tick name="sidebar_unreads" byDefault={false} marked words={<><I.Unreads size={16} /> {t("unreads")}</>} />
      {ROWS.map(([row, word, Icon]) => (
        <label key={row} className="m-preferences-choice m-pref-marked">
          <input type="checkbox" checked={!hidden.includes(row)} onChange={() => show(row, hidden.includes(row))} />
          <span><Icon size={16} /> {t(word)}</span>
        </label>
      ))}
      <hr className="m-preferences-line" />
      <FilterAndSort t={t} />
      <hr className="m-preferences-line" />
      <h3>{t("prefSidebarArrange")}</h3>
      <Tick name="sidebar_dm_photos" byDefault words={t("prefDmPhotos")} />
      <Tick name="sidebar_split_private" byDefault={false} words={t("prefSplitPrivate")} />
      <Tick name="sidebar_split_direct" byDefault={false} words={t("prefSplitDirect")} />
      <Tick name="sidebar_mentions_top" byDefault words={top === undefined ? mentions : <>{mentions}<span className="m-badge" aria-hidden="true">1</span>{top}</>} />
      <Tick name="sidebar_external_section" byDefault words={t("prefExternalSection")} />
      <Tick name="sidebar_online_first" byDefault={false} words={t("prefOnlineFirst")} />
      <Tick name="sidebar_hide_muted" byDefault={false} words={t("prefHideMuted")} />
    </section>
  );
}
