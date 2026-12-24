// The preferences window ("환경설정"): its list of parts on the left and the
// chosen one beside. 가용성 — working hours, notifications allowed on weekdays
// or every day between two times (paused outside them); 알림 — how and of what
// one is notified (NotifyPreferences.tsx). 모양 — the color mode and the theme
// (Themes.tsx); each other part in its own file. On a phone, one at a time: the
// list of parts, and a part pressed in it, whole, with the way back to the
// list.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useState } from "react";

import { Over } from "./Confirm";
import { ReadFailed } from "./FailedLine";
import { GuideLink } from "./guide";
import { SelectField } from "./SelectField";
import { ThemeSaveBand } from "./ThemeSaveBand";
import { dropPendingTheme, savePendingTheme, usePendingTheme } from "./themePreview";
import { broadcast } from "./liveBus";
import * as I from "./icons";
import { colorMode, focusDark, setColorMode, setFocusDark } from "./palette";
import { ColorModes, ThemeTabs } from "./Themes";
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
import { clockShape, readMyPrefs, setMyPref, useMyPrefs, useMyPrefsRead, useMyPrefsWhy } from "./myPrefs";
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
 * asked only of one who chose light — and the reader's theme — theirs on every device, over the
 * workspace's. */
function Appearance({ t }: { t: Words }) {
  const [mode, setMode] = useState(colorMode);
  const [dark, setDark] = useState(focusDark);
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
      <ThemeTabs t={t} light={document.documentElement.dataset.mode === "light"} />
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
  const prefs = useMyPrefs();
  const known = useMyPrefsRead();
  const why = useMyPrefsWhy();
  // The keywords being typed, null while they are as the server has them.
  const [typed, setTyped] = useState<string | null>(null);
  const keywords = typed ?? prefs.highlight_words ?? "";
  const set = setMyPref;
  const clock = (value: string) => new Intl.DateTimeFormat(props.language, clockShape()).format(new Date(`2000-01-01T${value}`));
  // A theme looked at and not saved is asked about as one leaves 모양 or the window (ThemeSaveBand.tsx).
  const pending = usePendingTheme();
  const [asking, setAsking] = useState<(() => void) | null>(null);
  const guard = (go: () => void) => (pending ? setAsking(() => go) : go());
  const close = () => guard(props.onClose);
  useEffect(() => () => dropPendingTheme(), []);
  const timeSelect = (name: string, fallback: string, label: string) => (
    <div className="m-pref-time">
      <SelectField label={label} value={prefs[name] || fallback} options={HALF_HOURS.map((one) => ({ value: one, label: clock(one) }))} onChange={(value) => set(name, value)} />
    </div>
  );
  return (
    <Over onClose={close}>
      <div className={`m-modal m-preferences${phone ? (listing ? " m-listing" : " m-showing") : ""}`} role="dialog" aria-label={t("preferences")}
        onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          {phone && !listing && (
            <button type="button" className="m-icon-button m-phone-back" aria-label={t("back")} onClick={() => guard(() => setListing(true))}><I.ArrowLeft size={20} /></button>
          )}
          <h2>{phone && !listing && shownPart ? t(shownPart[1]) : t("preferences")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={18} /></button>
        </div>
        <div className="m-preferences-body">
          <nav className="m-preferences-nav" role="tablist" aria-orientation="vertical">
            {PARTS.map(([one, word, Icon]) => (
              <button key={one} type="button" role="tab" aria-selected={props.section === one} onClick={() => (one === props.section ? setListing(false) : guard(() => (props.onSection(one), setListing(false))))}>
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
            ) : !known ? (
              // Nothing is shown as the reader's choice before it is read.
              why ? <ReadFailed t={t} why={why} words={t("preferencesFailed")} onRetry={() => void readMyPrefs()} /> : <div className="m-older" aria-busy="true" />
            ) : props.section === "vip" ? (
              <VipPreferences t={t} me={props.me} prefs={prefs} set={set} />
            ) : props.section === "accessibility" ? (
              <AccessibilityPreferences t={t} language={props.language} onClose={props.onClose} onNotifications={() => props.onSection("notifications")} />
            ) : props.section === "availability" ? (
              <section>
                <h3 className="m-pref-title m-pref-part">{t("availability")}</h3>
                <h3>{t("workingHours")}</h3>
                <p>{t("workingHoursHint")}</p>
                <p className="m-pref-label">{t("allowNotifications")}</p>
                <div className="m-preferences-row m-pref-hours">
                  <div className="m-pref-days">
                    <SelectField label={t("allowNotifications")} value={prefs.dnd_days || "weekdays"}
                      options={[{ value: "weekdays", label: t("weekdays") }, { value: "every_day", label: t("everyDay") }]} onChange={(value) => set("dnd_days", value)} />
                  </div>
                  {timeSelect("dnd_end_hour", "09:00", t("startTime"))}
                  <span>~</span>
                  {timeSelect("dnd_start_hour", "17:00", t("endTime"))}
                </div>
                {(prefs.dnd_days || "weekdays") === "weekdays" && <p className="m-preferences-note">{t("noWeekendNotifications")}</p>}
                <hr className="m-preferences-line" />
                <h3>{t("autoStatus")}</h3>
                <p>{t("autoStatusHint")}</p>
                <p className="m-field-label">{t("autoStatusFor")}</p>
                <label className="m-preferences-choice">
                  <input type="checkbox" checked={prefs.auto_status_huddle !== "false"} onChange={() => set("auto_status_huddle", prefs.auto_status_huddle === "false" ? "" : "false")} />
                  <span>{sentencePlaces({ status: <>🎧 <strong>{t("statusHuddle")}</strong></> }, (at) => t("autoStatusOnCall", at))}</span>
                </label>
                <label className="m-preferences-choice">
                  <input type="checkbox" checked={prefs.auto_status_focus !== "false"} onChange={() => set("auto_status_focus", prefs.auto_status_focus === "false" ? "" : "false")} />
                  <span>{sentencePlaces({ status: <>🔭 <strong>{t("statusFocus")}</strong></> }, (at) => t("autoStatusInFocus", at))}</span>
                </label>
                <label className="m-preferences-choice">
                  <input type="checkbox" checked={prefs.auto_status_off_hours === "true"} onChange={() => set("auto_status_off_hours", prefs.auto_status_off_hours === "true" ? "" : "true")} />
                  <span>{sentencePlaces({ status: <>🕰️ <strong>{t("statusOffHours")}</strong></> }, (at) => t("autoStatusOutsideHours", at))}</span>
                </label>
              </section>
            ) : (
              <NotifyPreferences t={t} language={props.language} keywords={(
                <>
                  <h3>{t("channelKeywords")}</h3>
                  <p className="m-preferences-note">{t("channelKeywordsAbout")} <GuideLink to="notifications">{t("keywordsLearnMore")}</GuideLink></p>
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
        {asking && (
          <ThemeSaveBand t={t} onKeepEditing={() => setAsking(null)} onDiscard={() => (dropPendingTheme(), setAsking(null))}
            onSave={() => (savePendingTheme(), setAsking(null), asking())} />
        )}
      </div>
    </Over>
  );
}
