// 환경설정 › 접근성, as Slack's: the simplified layout, turned on and off, and
// how a message's tools show in it; the reminder to describe a picture as it
// is uploaded (the workspace may ask it of everyone); other display options
// — links underlined, animation; the keyboard — what ↑ does in a message
// field, and how a list's keys move; what a screen reader says of a message
// and is told as it comes, a huddle's emoji read and heard.
import { setMyPref, useMyPref } from "./myPrefs";
import { PrefRadios, PrefTick } from "./prefParts";
import { useNameRules } from "./quick";
import { narrow } from "./phone";
import { ReadingPreferences } from "./ReadingPreferences";
import { setSimple, useSimple } from "./oneAtATime";
import { broadcast } from "./liveBus";
import type { Words } from "./words";

const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

/** Opens the keyboard shortcuts pane, the preferences closed. */
function openShortcuts(close: () => void) {
  close();
  broadcast({ type: "open_shortcuts" });
}

export function AccessibilityPreferences({ t, language, onNotifications, onClose }: { t: Words; language: string; onNotifications: () => void; onClose: () => void }) {
  // The workspace asks everyone for a picture's words (admin › settings).
  const forcedAlt = useNameRules().altReminder === "always";
  const alt = useMyPref("alt_text_reminder") === "true";
  const simple = useSimple();
  const [lead, tail = ""] = t("a11yKeysLearn", { link: "\u0000" }).split("\u0000");
  const [press, after = ""] = t("a11yUpPress", { key: "\u0000" }).split("\u0000");
  return (
    <section>
      <h3 className="m-pref-title">{t("a11yDisplay")}</h3>
      {!narrow() && (
        <>
          <h4>{t("simpleTitle")}</h4>
          <p className="m-pref-about">{t("simpleAbout")}</p>
          <button type="button" className="m-outline m-pref-gap" onClick={() => (simple || onClose(), setSimple(!simple))}>{t(simple ? "simpleTurnOff" : "simpleTurnOn")}</button>
        </>
      )}
      {simple && <h4>{t("simpleTools")}</h4>}
      {simple && (
        <PrefRadios name="simple_tools" choices={[
          ["", t("simpleToolsFolded"), t("simpleToolsFoldedAbout")],
          ["hover", t("simpleToolsHover"), t("simpleToolsHoverAbout")],
        ]} />
      )}
      <h4>{t("altReminderTitle")}</h4>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={forcedAlt || alt} disabled={forcedAlt} onChange={() => void setMyPref("alt_text_reminder", alt ? "" : "true")} />
        <span>{t("altReminderTick")}</span>
      </label>
      {forcedAlt && <p className="m-preferences-note">{t("altReminderForced")}</p>}
      <h4>{t("a11yOtherDisplay")}</h4>
      {simple ? (
        <label className="m-preferences-choice"><input type="checkbox" checked={false} disabled readOnly /><span>{t("a11yTabPreviews")}</span></label>
      ) : <PrefTick name="tab_previews" byDefault words={t("a11yTabPreviews")} />}
      <PrefTick name="underline_links" byDefault={false} words={t("a11yUnderline")} />
      <PrefTick name="animations" byDefault words={t("a11yAnimations")} hint={t("a11yAnimationsHint")} />
      <hr className="m-preferences-line" />
      <h3 className="m-pref-title">{t("a11yKeyboard")}</h3>
      <p className="m-pref-about">
        {lead}<button type="button" className="m-link-button" onClick={() => openShortcuts(onClose)}>{t("a11yKeysLink")}</button>{tail}
      </p>
      <h4>{press}<kbd>↑</kbd>{after}</h4>
      <PrefRadios name="empty_up" choices={[
        ["list", t("a11yUpList"), t("a11yUpListHint")],
        ["", t("a11yUpEmpty"), t("a11yUpListHint")],
        ["edit", t("a11yUpEdit"), t("a11yUpEditHint")],
      ]} />
      <p className="m-preferences-note">{t("a11yUpNote")}<kbd>{MAC ? "⌘" : "Ctrl"}</kbd> + <kbd>↑</kbd> {t("a11yUpNoteEnd")}</p>
      <h4>{t("a11yListKeys")}</h4>
      <p className="m-pref-about">{t("a11yListKeysHint")}</p>
      <PrefRadios name="list_keyboard" choices={[
        ["", <>{t("a11yListEntry")}<span className="m-pref-plain">{t("a11yDefault")}</span></>, <span className="m-pref-about-line">{t("a11yListEntryHint")}</span>],
        ["full", <>{t("a11yListFull")}<span className="m-pref-plain">{t("a11yForAssistive")}</span></>, <span className="m-pref-about-line">{t("a11yListFullHint")}</span>],
      ]} />
      <hr className="m-preferences-line" />
      <h3 className="m-pref-title">{t("a11yReader")}</h3>
      <p className="m-pref-about">{t("a11yReaderAbout")}</p>
      <ReadingPreferences t={t} language={language} />
      <h4>{t("a11yReaderAnnounce")}</h4>
      <PrefTick name="reader_new_messages" byDefault words={t("a11yReadNew")} />
      <PrefTick name="reader_huddle_reactions" byDefault words={t("a11yReadHuddleReactions")} />
      <PrefTick name="reader_huddle_sounds" byDefault words={t("a11yHuddleSounds")} />
      <p>
        {t("a11ySoundsLead")}<button type="button" className="m-link-button" onClick={onNotifications}>{t("notifications")}</button>{t("a11ySoundsTail")}
      </p>
    </section>
  );
}
