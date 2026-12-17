// 환경설정 › 고급, as Slack's: typing (smart quotes and symbols, Enter in a
// code block, what Enter does), searching (⌘F and ⌘K) and asking before ⌘Z
// unsends a message just sent.
import { useState } from "react";

import type { ConversationObject } from "./conversationsWire.generated";
import { setListed, setMyPref, useMyPref } from "./myPrefs";
import { setUnsendAsks, unsendAsks } from "./Unsend";
import type { Words } from "./words";
import { ReadFailed } from "./FailedLine";
import { useEvery } from "./useEvery";

function Tick(o: { name: string; byDefault: boolean; words: string; hint?: string }) {
  const value = useMyPref(o.name);
  const on = value === "" ? o.byDefault : value === "true";
  return (
    <label className="m-preferences-choice">
      <input type="checkbox" checked={on} onChange={() => void setMyPref(o.name, !on === o.byDefault ? "" : String(!on))} />
      {o.hint ? <span><strong>{o.words}</strong><br />{o.hint}</span> : <span>{o.words}</span>}
    </label>
  );
}

export function AdvancedPreferences({ t }: { t: Words }) {
  const newline = useMyPref("enter_newline") === "true";
  useMyPref("confirm_unsend");
  const [asks, setAsks] = useState(unsendAsks());
  return (
    <section>
      <h3>{t("prefTyping2")}</h3>
      <Tick name="smart_quotes" byDefault words={t("prefSmartQuotes")} hint={t("prefSmartQuotesHint")} />
      <Tick name="code_enter_newline" byDefault={false} words={t("prefCodeEnter")} hint={t("prefCodeEnterHint")} />
      <Tick name="format_markup" byDefault={false} words={t("prefMarkup")} hint={t("prefMarkupHint")} />
      <Tick name="simple_links" byDefault words={t("prefSimpleLinks")} hint={t("prefSimpleLinksHint")} />
      <p className="m-field-label">{t("prefEnterTitle")}</p>
      <label className="m-preferences-choice">
        <input type="radio" name="enter" checked={!newline} onChange={() => void setMyPref("enter_newline", "")} />
        <span>{t("prefEnterSends")}</span>
      </label>
      <label className="m-preferences-choice">
        <input type="radio" name="enter" checked={newline} onChange={() => void setMyPref("enter_newline", "true")} />
        <span>{t("prefEnterNewline")}</span>
      </label>
      <hr className="m-preferences-line" />
      <h3>{t("prefSearchOptions")}</h3>
      <Tick name="cmd_f_search" byDefault={false} words={t("prefCmdF")} hint={t("prefCmdFHint")} />
      <Tick name="cmd_k_switcher" byDefault words={t("prefCmdK")} hint={t("prefCmdKHint")} />
      <SearchOptions t={t} />
      <hr className="m-preferences-line" />
      <h3>{t("prefConfirms")}</h3>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={asks} onChange={() => (void setUnsendAsks(!asks), setAsks(!asks))} />
        <span>{t("prefConfirmUnsend")}</span>
      </label>
      <Tick name="away_ask" byDefault words={t("prefAwayAsk")} />
      <Tick name="link_warning" byDefault words={t("prefLinkWarning")} />
      <Tick name="external_file_warning" byDefault words={t("prefExternalFiles")} />
      <Tick name="external_canvas_warning" byDefault words={t("prefExternalCanvases")} />
    </section>
  );
}

/** The channels left out of searches, and the order a search starts in. */
function SearchOptions({ t }: { t: Words }) {
  const left = useMyPref("search_exclude").split(",").filter(Boolean);
  const sort = useMyPref("search_sort");
  const all = useEvery<ConversationObject>("conversations.list", "channels", { types: "public_channel,private_channel" });
  const channels = all.items.filter((one) => one.name && one.is_member).map((one) => ({ id: one.id, name: one.name ?? "" }));
  const [typed, setTyped] = useState("");
  const wanted = typed.trim().toLowerCase();
  const offered = wanted ? channels.filter((one) => !left.includes(one.id) && one.name.toLowerCase().includes(wanted)).slice(0, 6) : [];
  return (
    <>
      <p className="m-field-label">{t("prefSearchExclude")}</p>
      {all.why && <ReadFailed t={t} why={all.why} words={t("channelsFailed")} onRetry={all.again} />}
      <div className="m-setting-chips">
        {left.map((id) => (
          <span key={id} className="m-setting-chip">
            # {channels.find((one) => one.id === id)?.name ?? id}
            <button type="button" className="m-icon-button" aria-label={t("remove")} onClick={() => void setListed("search_exclude", id, false)}>×</button>
          </span>
        ))}
        <input className="m-preferences-input" value={typed} placeholder={t("prefSearchExcludeHint")} onChange={(event) => setTyped(event.target.value)} />
      </div>
      {offered.map((one) => (
        <button key={one.id} type="button" className="m-settings-row" onClick={() => (void setListed("search_exclude", one.id, true), setTyped(""))}># {one.name}</button>
      ))}
      <p className="m-field-label">{t("prefSearchSort")}</p>
      <select className="m-preferences-select" value={sort} aria-label={t("prefSearchSort")} onChange={(event) => void setMyPref("search_sort", event.target.value)}>
        <option value="">{t("mostRelevant")}</option>
        <option value="newest">{t("newestFirst")}</option>
        <option value="oldest">{t("oldestFirst")}</option>
        <option value="last">{t("prefSearchSortLast")}</option>
      </select>
      {sort === "last" && <p className="m-preferences-note">{t("prefSearchSortLastHint")}</p>}
    </>
  );
}
