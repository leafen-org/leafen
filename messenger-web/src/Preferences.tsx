// The preferences window, as Slack's ("환경설정"): its list of parts on the
// left and the chosen one beside. 가용성 — working hours, notifications
// allowed on weekdays or every day between two times (paused outside them);
// 알림 — how and of what one is notified (NotifyPreferences.tsx). 모양 — the
// color mode and the theme (Themes.tsx); each other part in its own file.
// Slack's Salesforce and Slack AI are left out. On a phone, as Slack's app,
// one at a time: the list of parts, and a part pressed in it, whole, with the
// way back to the list.
import { useState } from "react";

import { act } from "./act";
import { Over } from "./Confirm";
import { ReadFailed } from "./FailedLine";
import { broadcast } from "./liveBus";
import * as I from "./icons";
import { colorMode, focusDark, setColorMode, setFocusDark } from "./palette";
import { usePrefs } from "./usePrefs";
import { ColorModes, pickTheme, ThemeCards, useTheme } from "./Themes";
import { VipPreferences } from "./VipPreferences";
import { NavPreferences } from "./NavPreferences";
import { HomePreferences } from "./HomePreferences";
import { MessagesPreferences } from "./MessagesPreferences";
import { LanguagePreferences } from "./LanguagePreferences";
import { AdvancedPreferences } from "./AdvancedPreferences";
import { AudioPreferences } from "./AudioPreferences";
import { ReadPreferences } from "./ReadPreferences";
import { PrivacyPreferences } from "./PrivacyPreferences";
import { NotifyPreferences } from "./NotifyPreferences";
import { AccessibilityPreferences } from "./AccessibilityPreferences";
import { ConnectedPreferences } from "./ConnectedPreferences";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";
import { narrow, useNarrow } from "./phone";

export type PreferencesSection =
  "availability" | "notifications" | "vip" | "navigation" | "home" | "appearance" | "messages" | "language" | "accessibility" | "read" | "audio" | "connected" | "privacy" | "advanced";

const PARTS = [
  ["availability", "availability", I.Clock],
  ["notifications", "notifications", I.Bell],
  ["vip", "vipPart", I.Star],
  ["navigation", "navPart", I.Directory],
  ["home", "home", I.Home],
  ["appearance", "appearance", I.Formatting],
  ["messages", "prefMessagesPart", I.Bubbles],
  ["language", "prefLanguagePart", I.Directory],
  ["accessibility", "prefAccessibility", I.Person],
  ["read", "readPrefPart", I.CheckCircle],
  ["audio", "prefAudioPart", I.Headphones],
  ["connected", "connectedTitle", I.Apps],
  ["privacy", "prefPrivacyPart", I.Lock],
  ["advanced", "prefAdvancedPart", I.Gear],
] as const;

const HALF_HOURS = Array.from({ length: 48 }, (_, i) => `${String(Math.floor(i / 2)).padStart(2, "0")}:${i % 2 ? "30" : "00"}`);

/** "모양": light, dark or the computer's, whether focus mode draws dark —
 * asked, as Slack asks it, only of one who chose light — and the reader's
 * theme — theirs on every device, over the workspace's. */
function Appearance({ t }: { t: Words }) {
  const [mode, setMode] = useState(colorMode);
  const [dark, setDark] = useState(focusDark);
  const theme = useTheme();
  return (
    <section>
      <h3>{t("colorMode")}</h3>
      <p>{t("colorModeHint")}</p>
      <ColorModes t={t} mode={mode} choose={(one) => (setColorMode(one), setMode(one))} />
      {mode === "light" && (
        <label className="m-preferences-choice">
          <input
            type="checkbox"
            checked={dark}
            onChange={() => {
              setFocusDark(!dark);
              setDark(!dark);
            }}
          />
          <span>{t("focusAlwaysDark")}</span>
        </label>
      )}
      <h3 className="m-theme-head">{t("theme")}</h3>
      {theme.read ? <ThemeCards t={t} theme={theme.theme} pick={pickTheme} /> : <div className="m-older" aria-busy="true" />}
    </section>
  );
}

export function Preferences(props: {
  t: Words;
  language: string;
  me: string;
  section: PreferencesSection;
  // Opened without a part named: on a phone, the list first.
  listFirst?: boolean;
  onSection: (section: PreferencesSection) => void;
  onClose: () => void;
}) {
  const { t } = props;
  const phone = useNarrow();
  const [listing, setListing] = useState(() => narrow() && Boolean(props.listFirst));
  const shownPart = PARTS.find(([one]) => one === props.section);
  const read = usePrefs();
  const prefs = read.prefs ?? {};
  // The keywords being typed, null while they are as the server has them.
  const [typed, setTyped] = useState<string | null>(null);
  const keywords = typed ?? prefs.highlight_words ?? "";
  const set = (name: string, value: string) => {
    const before = prefs[name] ?? "";
    read.put(name, value);
    return act("users.prefs.set", { name, value }, () => read.put(name, before));
  };
  const clock = (value: string) => new Intl.DateTimeFormat(props.language, clockShape()).format(new Date(`2000-01-01T${value}`));
  const timeSelect = (name: string, fallback: string) => (
    <select value={prefs[name] || fallback} onChange={(event) => set(name, event.target.value)}>
      {HALF_HOURS.map((one) => <option key={one} value={one}>{clock(one)}</option>)}
    </select>
  );
  return (
    <Over onClose={props.onClose}>
      <div className={`m-modal m-preferences${phone ? (listing ? " m-listing" : " m-showing") : ""}`} role="dialog" aria-label={t("preferences")}
        onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          {phone && !listing && (
            <button type="button" className="m-icon-button m-phone-back" aria-label={t("back")} onClick={() => setListing(true)}><I.ArrowLeft size={20} /></button>
          )}
          <h2>{phone && !listing && shownPart ? t(shownPart[1]) : t("preferences")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-preferences-body">
          <nav className="m-preferences-nav" role="tablist" aria-orientation="vertical">
            {PARTS.map(([one, word, Icon]) => (
              <button key={one} type="button" role="tab" aria-selected={props.section === one} onClick={() => (props.onSection(one), setListing(false))}>
                <Icon size={16} />
                <span>{t(word)}</span>
              </button>
            ))}
          </nav>
          <div className="m-preferences-pane">
            {props.section === "appearance" ? (
              <Appearance t={t} />
            ) : props.section === "navigation" ? (
              <NavPreferences t={t} />
            ) : props.section === "home" ? (
              <HomePreferences t={t} />
            ) : props.section === "messages" ? (
              <MessagesPreferences t={t} language={props.language} me={props.me} />
            ) : props.section === "language" ? (
              <LanguagePreferences t={t} language={props.language} />
            ) : props.section === "advanced" ? (
              <AdvancedPreferences t={t} />
            ) : props.section === "audio" ? (
              <AudioPreferences t={t} />
            ) : props.section === "read" ? (
              <ReadPreferences t={t} />
            ) : props.section === "connected" ? (
              <ConnectedPreferences t={t} onClose={props.onClose} />
            ) : props.section === "privacy" ? (
              <PrivacyPreferences t={t} me={props.me} onFind={() => (props.onClose(), broadcast({ type: "open_workspace_add" }))} />
            ) : read.prefs === null ? (
              // Nothing is shown as the reader's choice before it is read.
              read.why ? <ReadFailed t={t} why={read.why} words={t("preferencesFailed")} onRetry={() => void read.load()} /> : <div className="m-older" aria-busy="true" />
            ) : props.section === "vip" ? (
              <VipPreferences t={t} me={props.me} prefs={prefs} set={set} />
            ) : props.section === "accessibility" ? (
              <AccessibilityPreferences t={t} onClose={props.onClose} onNotifications={() => props.onSection("notifications")} />
            ) : props.section === "availability" ? (
              <section>
                <h3>{t("workingHours")}</h3>
                <p>{t("workingHoursHint")}</p>
                <div className="m-preferences-row">
                  <span>{t("allowNotifications")}</span>
                  <select value={prefs.dnd_days || "weekdays"} onChange={(event) => set("dnd_days", event.target.value)}>
                    <option value="weekdays">{t("weekdays")}</option>
                    <option value="every_day">{t("everyDay")}</option>
                  </select>
                  {timeSelect("dnd_end_hour", "09:00")}
                  <span>~</span>
                  {timeSelect("dnd_start_hour", "17:00")}
                </div>
                {(prefs.dnd_days || "weekdays") === "weekdays" && <p className="m-preferences-note">{t("noWeekendNotifications")}</p>}
                <hr className="m-preferences-line" />
                <h3>{t("autoStatus")}</h3>
                <p>{t("autoStatusHint")}</p>
                <p className="m-field-label">{t("autoStatusFor")}</p>
                <label className="m-preferences-choice">
                  <input type="checkbox" checked={prefs.auto_status_huddle !== "false"} onChange={() => set("auto_status_huddle", prefs.auto_status_huddle === "false" ? "" : "false")} />
                  <span>{t("autoStatusHuddle")} 🎧 <strong>{t("statusHuddle")}</strong></span>
                </label>
                <label className="m-preferences-choice">
                  <input type="checkbox" checked={prefs.auto_status_focus !== "false"} onChange={() => set("auto_status_focus", prefs.auto_status_focus === "false" ? "" : "false")} />
                  <span>{t("autoStatusFocus")} 🔭 <strong>{t("statusFocus")}</strong></span>
                </label>
                <label className="m-preferences-choice">
                  <input type="checkbox" checked={prefs.auto_status_off_hours === "true"} onChange={() => set("auto_status_off_hours", prefs.auto_status_off_hours === "true" ? "" : "true")} />
                  <span>{t("autoStatusOffHours")} 🕰️ <strong>{t("statusOffHours")}</strong></span>
                </label>
              </section>
            ) : (
              <NotifyPreferences t={t} language={props.language} keywords={(
                <>
                  <h3>{t("channelKeywords")}</h3>
                  <p className="m-preferences-note">{t("channelKeywordsAbout")}</p>
                  <textarea
                    className="m-preferences-input m-preferences-words"
                    rows={4}
                    aria-label={t("channelKeywords")}
                    value={keywords}
                    onChange={(event) => setTyped(event.target.value)}
                    onBlur={() => {
                      if (typed === null || typed.trim() === (prefs.highlight_words ?? "")) return setTyped(null);
                      void set("highlight_words", typed.trim()).then((went) => went && setTyped(null));
                    }}
                  />
                  <p className="m-preferences-note">{t("channelKeywordsHint")}</p>
                </>
              )} />
            )}
          </div>
        </div>
      </div>
    </Over>
  );
}
