// 환경설정 › 고급: typing (smart quotes and symbols, Enter in a code block,
// what Enter does), searching (⌘F and ⌘G, ⌘K) and asking before ⌘Z unsends a
// message just sent.
import { useState } from "react";

import { AT, ChannelWordsOf } from "./channelMark";
import type { ConversationObject } from "./conversationsWire.generated";
import { setListed, setMyPref, useMyPref } from "./myPrefs";
import { PrefTick } from "./prefParts";
import { channelsByName } from "./nameOrder";
import { setUnsendAsks, unsendAsks } from "./Unsend";
import type { Word, Words } from "./words";
import { ReadFailed } from "./FailedLine";
import { useEvery } from "./useEvery";


export function AdvancedPreferences({ t }: { t: Words }) {
  const newline = useMyPref("enter_newline") === "true";
  useMyPref("confirm_unsend");
  const [asks, setAsks] = useState(unsendAsks());
  return (
    <section>
      <h3>{t("prefTyping2")}</h3>
      <PrefTick name="smart_quotes" byDefault words={t("prefSmartQuotes")} hint={<SmartQuotes t={t} />} />
      <PrefTick name="code_enter_newline" byDefault={false} words={t("prefCodeEnter")} hint={t("prefCodeEnterHint")} />
      <PrefTick name="format_markup" byDefault={false} words={t("prefMarkup")} hint={t("prefMarkupHint")} />
      <PrefTick name="simple_links" byDefault words={t("prefSimpleLinks")} hint={t("prefSimpleLinksHint")} />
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
      <PrefTick name="cmd_f_search" byDefault={false} words={t("prefCmdF")} hint={t("prefCmdFHint")} />
      <PrefTick name="cmd_k_switcher" byDefault words={t("prefCmdK")} hint={t("prefCmdKHint")} />
      <SearchOptions t={t} />
      <hr className="m-preferences-line" />
      <h3>{t("prefConfirms")}</h3>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={asks} onChange={() => (void setUnsendAsks(!asks), setAsks(!asks))} />
        <span>{t("prefConfirmUnsend")}</span>
      </label>
      <PrefTick name="away_ask" byDefault words={t("prefAwayAsk")} />
      <PrefTick name="link_warning" byDefault words={t("prefLinkWarning")} />
      <PrefTick name="external_file_warning" byDefault words={t("prefExternalFiles")} />
      <PrefTick name="external_canvas_warning" byDefault words={t("prefExternalCanvases")} />
    </section>
  );
}

// What smart quotes and symbols turn into what, a line each, the characters
// typed and drawn set apart.
const SMART: [Word, string[]][] = [
  ["prefSmartQuotes1", ['" "', "“ ”"]],
  ["prefSmartQuotes2", ["--", "—"]],
  ["prefSmartQuotes3", ["...", "…"]],
  ["prefSmartQuotes4", ["-", ">", "<", "-", "→", "←"]],
];

function SmartQuotes({ t }: { t: Words }) {
  return SMART.map(([word, chips], line) => (
    <span key={word}>
      {line > 0 && <br />}
      {t(word).split(/\{(\d)\}/).map((part, at) => (at % 2 ? <code key={at} className="m-pref-chip">{chips[Number(part)]}</code> : part))}
    </span>
  ));
}

/** The channels left out of searches, and the order a search starts in. */
function SearchOptions({ t }: { t: Words }) {
  const left = useMyPref("search_exclude").split(",").filter(Boolean);
  const sort = useMyPref("search_sort");
  const all = useEvery<ConversationObject>("conversations.list", "channels", { types: "public_channel,private_channel" });
  const channels = channelsByName(all.items).filter((one) => one.name && one.is_member).map((one) => ({ id: one.id, name: one.name ?? "" }));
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
            <ChannelWordsOf id={id} said={`# ${AT}`} name={channels.find((one) => one.id === id)?.name ?? id} />
            <button type="button" className="m-icon-button" aria-label={t("remove")} onClick={() => void setListed("search_exclude", id, false)}>×</button>
          </span>
        ))}
        <input className="m-preferences-input" value={typed} placeholder={t("prefSearchExcludeHint")} onChange={(event) => setTyped(event.target.value)} />
      </div>
      {offered.map((one) => (
        <button key={one.id} type="button" className="m-settings-row" onClick={() => (void setListed("search_exclude", one.id, true), setTyped(""))}>
          <ChannelWordsOf id={one.id} said={`# ${AT}`} name={one.name} />
        </button>
      ))}
      <p className="m-field-label">{t("prefSearchSort")}</p>
      {/* Two choices; an order picked here before (newest or oldest) is kept until one is chosen. */}
      <div role="radiogroup" aria-label={t("prefSearchSort")}>
        <label className="m-preferences-choice">
          <input type="radio" name="search_sort" checked={sort === ""} onChange={() => void setMyPref("search_sort", "")} />
          <span>{t("prefSearchSortRelevant")}</span>
        </label>
        <label className="m-preferences-choice m-pref-radio-about">
          <input type="radio" name="search_sort" checked={sort === "last"} onChange={() => void setMyPref("search_sort", "last")} />
          <span>{t("prefSearchSortLast")}<br /><span className="m-pref-about-line">{t("prefSearchSortLastHint")}</span></span>
        </label>
      </div>
    </>
  );
}
