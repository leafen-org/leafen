// 환경설정 › 메시지 및 미디어, as Slack's: names (an author's and a mention's,
// full or display names), the theme (clean or compact), more options (who
// is typing, a 24-hour clock, colour swatches), emoji (the default skin tone, emoji as words, jumbo
// emoji, one-click reactions) and inline media and links (uploaded
// pictures and files, linked websites' pictures and words), each with its
// example as Slack's (prefExamples.tsx). Bringing email into the messenger
// is left out (no mail comes in).
import { useState } from "react";

import { EmojiFace } from "./EmojiFace";
import { EmojiPicker } from "./EmojiPicker";
import { setSkinTone, skinTone } from "./emoji";
import { setMyPref, useMyPref } from "./myPrefs";
import { useNameRules, useQuick } from "./quick";
import { NamesExample, ReactionsExample, ThemeExample } from "./prefExamples";
import { Under } from "./Under";
import type { Words } from "./words";

const TONES = ["✋", "✋🏻", "✋🏼", "✋🏽", "✋🏾", "✋🏿"];

/** A tick kept as a preference: "" while it stands as it comes. */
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

export function MessagesPreferences({ t, language, me }: { t: Words; language: string; me: string }) {
  const [tone, setTone] = useState(skinTone().tone);
  const rules = useNameRules();
  const author = useMyPref("names_author") || (rules.realNames ? "real" : "display");
  const mention = useMyPref("names_mention") || (rules.realNamesInMentions ? "real" : "display");
  const compact = useMyPref("message_theme") === "compact";
  const radios = (name: string, value: string, choices: [string, string][]) =>
    choices.map(([one, words]) => (
      <label key={one} className="m-preferences-choice">
        <input type="radio" name={name} checked={value === one} onChange={() => void setMyPref(name, one)} />
        <span>{words}</span>
      </label>
    ));
  return (
    <section>
      <h3>{t("prefNames")}</h3>
      <p className="m-field-label">{t("prefNamesAuthor")}</p>
      {radios("names_author", author, [["real", t("prefFullName")], ["display", t("prefDisplayName")]])}
      <p className="m-field-label">{t("prefNamesMention")}</p>
      {radios("names_mention", mention, [["real", t("prefFullName")], ["display", t("prefDisplayName")]])}
      <NamesExample t={t} language={language} me={me} />
      <hr className="m-preferences-line" />
      <h3>{t("prefTheme")}</h3>
      {radios("message_theme", compact ? "compact" : "", [["", t("prefThemeClean")], ["compact", t("prefThemeCompact")]])}
      <ThemeExample t={t} language={language} compact={compact} />
      <hr className="m-preferences-line" />
      <h3>{t("prefMoreOptions")}</h3>
      <Tick name="display_typing" byDefault words={t("prefTyping")} />
      <Tick name="clock_24" byDefault={false} words={t("prefClock24")} />
      <Tick name="color_swatches" byDefault words={t("prefSwatches")} />
      <hr className="m-preferences-line" />
      <h3>{t("prefEmoji")}</h3>
      <p className="m-field-label">{t("prefSkinTone")}</p>
      <p className="m-preferences-note">{t("prefSkinToneHint")}</p>
      <div className="m-skin-tones" role="radiogroup" aria-label={t("prefSkinTone")}>
        {TONES.map((face, at) => (
          <button key={face} type="button" role="radio" aria-checked={tone === at + 1} onClick={() => (setSkinTone(at + 1), setTone(at + 1))}>{face}</button>
        ))}
      </div>
      <Tick name="emoji_plain" byDefault={false} words={t("prefEmojiPlain")} />
      <Tick name="emoticons_convert" byDefault words={t("prefEmoticons")} />
      <Tick name="emoji_jumbo" byDefault words={t("prefJumbo")} hint={t("prefJumboHint")} />
      <Tick name="quick_reactions" byDefault words={t("prefQuickReactions")} />
      <QuickChoice t={t} language={language} />
      <hr className="m-preferences-line" />
      <h3>{t("prefInlineMedia")}</h3>
      <Tick name="inline_uploads" byDefault words={t("prefInlineUploads")} />
      <Tick name="link_images" byDefault words={t("prefLinkImages")} />
      <Tick name="link_previews" byDefault words={t("prefLinkPreviews")} />
    </section>
  );
}

/** Which three the one-press reactions are: one's most used, or three one
 * picks, each a press opening the emoji picker; and how they look. */
function QuickChoice({ t, language }: { t: Words; language: string }) {
  const on = useMyPref("quick_reactions") !== "false";
  const mode = useMyPref("quick_reactions_mode");
  const quick = useQuick();
  const [picking, setPicking] = useState<number | null>(null);
  if (!on) return null;
  const pick = (name: string) => {
    if (picking === null) return;
    const next = [...quick];
    next[picking] = name;
    setPicking(null);
    void setMyPref("quick_reactions_mine", next.join(","));
    void setMyPref("quick_reactions_mode", "custom");
  };
  return (
    <div className="m-quick-choice">
      <label className="m-preferences-choice">
        <input type="radio" name="quick-mode" checked={mode === "frequent"} onChange={() => void setMyPref("quick_reactions_mode", "frequent")} />
        <span>{t("prefQuickFrequent")}</span>
      </label>
      <label className="m-preferences-choice">
        <input type="radio" name="quick-mode" checked={mode !== "frequent"} onChange={() => void setMyPref("quick_reactions_mode", "custom")} />
        <span>{t("prefQuickCustom")}<br /><small>{t("prefQuickCustomHint")}</small></span>
      </label>
      {mode !== "frequent" && (
        <div className="m-quick-slots">
          {quick.map((name, at) => (
            <span key={`${at}-${name}`} className="m-menu-holder">
              <button type="button" className="m-quick-slot" aria-label={t("prefQuickSlot", { number: at + 1 })} onClick={() => setPicking(at)}>
                <EmojiFace name={name} />
              </button>
              {picking === at && (
                <Under plain label={t("prefQuickSlot", { number: at + 1 })} onClose={() => setPicking(null)}>
                  <EmojiPicker t={t} onPick={pick} onClose={() => setPicking(null)} />
                </Under>
              )}
            </span>
          ))}
        </div>
      )}
      <p className="m-preferences-note">{t("prefQuickExample")}</p>
      <ReactionsExample t={t} language={language} quick={quick} />
    </div>
  );
}
