// 환경설정 › 알림: messaging defaults — how one is notified (banners on
// computers, on phones), what about (everything, or mentions and direct
// messages), and also thread replies, VIPs while paused, new huddles, and
// phones by settings of their own; what Activity shows; channel keywords;
// reminders' default time; when phones hear of what comes while one is away
// from the desktop, the summary after two weeks away, and emails (the
// account's, in Leafen's settings); sound and appearance — a message's words in
// its notice, no sound for messages or huddles, and the huddles' sound. The
// part's title and sound and appearance lead into the guide.
import { useState, type ReactNode } from "react";

import { inAppWindow } from "@leafen/shared-web/appWindow";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useMessengerPush } from "./DesktopPushBand";
import { GuideLink } from "./guide";
import * as I from "./icons";
import { clockShape, setMyPref, useMyPref } from "./myPrefs";
import { PrefPick, PrefTick } from "./prefParts";
import { useNameRules } from "./quick";
import { callSounds, playHuddleSound } from "./ringSounds";
import { SelectField } from "./SelectField";
import type { Word, Words } from "./words";

const HALF_HOURS = Array.from({ length: 48 }, (_, i) => `${String(Math.floor(i / 2)).padStart(2, "0")}:${i % 2 ? "30" : "00"}`);
// How long phones wait for one to be away, in their order.
const WAITS = ["now", "", "1", "2", "5", "10", "15", "20", "30"];

/** What goes with a choice of notices on computers (on): this browser's asked
 * for, where they aren't yet (ask), as it is turned on; and what to say under
 * it (note) where this browser does otherwise — refused, failed, or the ask
 * closed without an answer, as the band says it (DesktopPushBand), or an
 * address at which no browser takes any: plain http on the network. */
export function useDesktopNotices(on: boolean) {
  const push = useMessengerPush();
  const [asked, setAsked] = useState(false);
  const note: Word | "" = push.state === "documents" ? "desktopNoticesByDocuments" : push.state === "denied" ? "desktopNoticesDenied"
    : push.state === "unsupported" && !window.isSecureContext && !inAppWindow() ? "desktopNoticesNeedHttps"
    : push.state === "failed" ? "pushBandFailed" : asked && push.state === "off" ? "pushBandHowTo" : "";
  return {
    note: on ? note : "",
    role: push.state === "failed" ? "alert" : asked ? "status" : undefined,
    ask: () => void (push.state === "off" && (setAsked(true), push.turn(true))),
  } as const;
}

/** 데스크톱 알림: the reader's choice for every computer of theirs. */
function DesktopTick({ t }: { t: Words }) {
  const on = useMyPref("notify_desktop") !== "false";
  const notices = useDesktopNotices(on);
  return (
    <>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={on} onChange={() => {
          void setMyPref("notify_desktop", on ? "false" : "");
          if (!on) notices.ask();
        }} />
        <span>{t("notifyDesktopTick")}</span>
      </label>
      {notices.note && <p className="m-preferences-note m-preferences-under" role={notices.role}>{t(notices.note)}</p>}
    </>
  );
}

export function NotifyPreferences({ t, language, keywords }: { t: Words; language: string; keywords: ReactNode }) {
  const level = useMyPref("notify_default");
  const override = useMyPref("mobile_override") === "true";
  const clock = (value: string) => new Intl.DateTimeFormat(language, clockShape()).format(new Date(`2000-01-01T${value}`));
  const reminder = useMyPref("reminder_time") || "09:00";
  const sound = useMyPref("huddle_sound");
  const { firstLists } = useNameRules();
  const levels = [
    { value: "", label: t("notifyEverything") },
    { value: "mentions", label: t("notifyMentionsDms"), about: "@you, @channel, @here" },
    // One who chose nothing before reads it as it is.
    ...(level === "nothing" ? [{ value: "nothing", label: t("notifyNothing") }] : []),
  ];
  const waitWord = (one: string) => one === "now" ? t("phoneWaitNow") : one === "" ? t("phoneWaitAway") : t("phoneWaitMinutes", { count: Number(one) });
  return (
    <section className="m-pref-small">
      <div className="m-pref-title-row">
        <h3 className="m-pref-title">{t("notifyMessagingDefaults")}</h3>
        <GuideLink to="notifications" marked help>{t("notifyGuide")}</GuideLink>
      </div>
      <p className="m-pref-about">{t("notifyDefaultsHint")}</p>
      <h4>{t("notifyHow")}</h4>
      <p className="m-pref-about">{t("notifyHowHint")}</p>
      <DesktopTick t={t} />
      <PrefTick name="notify_mobile" byDefault words={t("notifyMobileTick")} />
      <h4>{t("notifyMeAbout")}</h4>
      <div className="m-preferences-pick">
        <SelectField label={t("notifyMeAbout")} value={level === "all" ? "" : level} options={levels}
          onChange={(next) => void setMyPref("notify_default", next)} />
      </div>
      <h4>{t("notifyAlsoAbout")}</h4>
      <PrefTick name="notify_threads" byDefault words={t("notifyThreadReplies")} />
      <PrefTick name="vip_always" byDefault={false} words={t("vipWhilePaused")} />
      <PrefTick name="notify_huddles" byDefault words={t("notifyNewHuddles")} />
      <label className="m-preferences-choice">
        <input type="checkbox" checked={override} onChange={() => {
          // Turned on, phones start where the computers are.
          if (!override) void setMyPref("notify_mobile_level", level === "mentions" || level === "nothing" ? level : "all");
          void setMyPref("mobile_override", override ? "" : "true");
        }} />
        <span>{t("notifyMobileOverride")}</span>
      </label>
      {override && (
        <div className="m-preferences-under">
          <PrefPick name="notify_mobile_level" label={t("notifyMobileLevel")} options={[
            { value: "all", label: t("notifyEverything") },
            { value: "mentions", label: t("notifyMentionsDms"), about: "@you, @channel, @here" },
            { value: "nothing", label: t("notifyNothing") },
          ]} />
        </div>
      )}
      <h4>{t("activityShowsTitle")}</h4>
      <p className="m-pref-about">{t("activityAnytime")}</p>
      {([["activity_dms", "showDms"], ["activity_all_posts", "showAllPostsPref"], ["activity_todos", "showTodosPref"]] as const).map(([name, word]) => (
        <ActivityTick key={name} name={name} words={t(word)} />
      ))}
      {keywords}
      <hr className="m-preferences-line" />
      <h3 className="m-pref-title">{t("remindersTitle")}</h3>
      <p className="m-pref-label">{t("reminderTimeLabel")}</p>
      {/* A time typed or picked, a clock before it. */}
      <div className="m-preferences-clock">
        <I.Clock size={16} />
        <SelectField search label={t("reminderTimeLabel")} value={reminder} options={HALF_HOURS.map((one) => ({ value: one, label: clock(one) }))}
          onChange={(value) => void setMyPref("reminder_time", value === "09:00" ? "" : value)} />
      </div>
      <p className="m-preferences-note m-pref-gap">{t("reminderTimeHint")}</p>
      <h4>{t("inactiveTitle")}</h4>
      <p className="m-pref-about">{sendTo(t)}</p>
      <PrefPick wide name="mobile_push_after" label={t("inactiveSendTo", { device: t("inactiveDevices") })} options={WAITS.map((one) => ({ value: one, label: waitWord(one) }))} />
      <PrefTick name="inactive_summary" byDefault words={t("inactiveSummary")} />
      <p className="m-pref-about">{t("emailNoticesNote")}</p>
      <button type="button" className="m-outline m-small" onClick={() => openOwnPlace("/settings/notifications")}>
        {t("emailNoticesButton")} <I.External size={12} />
      </button>
      <hr className="m-preferences-line" />
      <div className="m-pref-title-row">
        <h3 className="m-pref-title">{t("soundAppearance")}</h3>
        <GuideLink to="notifications" marked help><strong>{t("notifyHelp")}</strong></GuideLink>
      </div>
      <PrefTick name="notify_preview" byDefault words={<>{t("notifyPreviewTick")} <span className="m-dim">{t("notifyPreviewHint")}</span></>} />
      <PrefTick name="mute_messages" byDefault={false} words={t("muteMessages")} />
      <PrefTick name="mute_huddles" byDefault={false} words={t("muteHuddles")} />
      <p className="m-pref-label">{t("huddleSoundLabel")}</p>
      <div className="m-preferences-pick m-pref-sound">
        <SelectField label={t("huddleSoundLabel")} value={sound} options={callSounds(firstLists).map(([value, word]) => ({ value, label: t(word) }))}
          onChange={(next) => {
            void setMyPref("huddle_sound", next);
            // Picked, it is heard once.
            playHuddleSound(next);
          }} />
      </div>
    </section>
  );
}

/** "내 모바일 기기로 알림 전송:", the devices in bold. */
function sendTo(t: Words) {
  return <>{sentencePlaces({ device: <strong>{t("inactiveDevices")}</strong> }, (at) => t("inactiveSendTo", at))}</>;
}

/** What Activity shows: "0" not, "" as it comes, shown. */
function ActivityTick({ name, words }: { name: string; words: string }) {
  const value = useMyPref(name);
  return (
    <label className="m-preferences-choice">
      <input type="checkbox" checked={value !== "0"} onChange={() => void setMyPref(name, value === "0" ? "" : "0")} />
      <span>{words}</span>
    </label>
  );
}
