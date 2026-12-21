// 환경설정 › 알림, as Slack's: messaging defaults — how one is notified
// (banners on computers, on phones), what about (everything, or mentions and
// direct messages), and also thread replies, VIPs while paused, new huddles,
// and phones by settings of their own; what Activity shows; channel keywords;
// reminders' default time; when phones hear of what comes while one is away
// from the desktop, the summary after two weeks away, and emails (the
// account's, in Leafen's settings); sound and appearance — a message's words
// in its notice, no sound for messages or huddles, and the huddles' sound.
import { useState, type ReactNode } from "react";

import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import { useMessengerPush } from "./DesktopPushBand";
import * as I from "./icons";
import { clockShape, setMyPref, useMyPref } from "./myPrefs";
import { PrefPick, PrefTick } from "./prefParts";
import { HUDDLE_SOUNDS, playHuddleSound } from "./ringSounds";
import { SelectField } from "./SelectField";
import type { Word, Words } from "./words";

const HALF_HOURS = Array.from({ length: 48 }, (_, i) => `${String(Math.floor(i / 2)).padStart(2, "0")}:${i % 2 ? "30" : "00"}`);
// How long phones wait for one to be away, in Slack's order.
const WAITS = ["now", "", "1", "2", "5", "10", "15", "20", "30"];

/** 데스크톱 알림: the reader's choice for every computer of theirs — turned
 * on, this browser's notices are asked for too, where they aren't yet. The
 * tick is the choice, so what this browser does is said under it where the
 * two differ: refused, failed, or the ask closed without an answer, as the
 * band says it (DesktopPushBand). */
function DesktopTick({ t }: { t: Words }) {
  const on = useMyPref("notify_desktop") !== "false";
  const push = useMessengerPush();
  const [asked, setAsked] = useState(false);
  const note: Word | "" = push.state === "documents" ? "desktopNoticesByDocuments" : push.state === "denied" ? "desktopNoticesDenied"
    : push.state === "failed" ? "pushBandFailed" : asked && push.state === "off" ? "pushBandHowTo" : "";
  return (
    <>
      <label className="m-preferences-choice">
        <input type="checkbox" checked={on} onChange={() => {
          void setMyPref("notify_desktop", on ? "false" : "");
          if (!on && push.state === "off") (setAsked(true), push.turn(true));
        }} />
        <span>{t("notifyDesktopTick")}</span>
      </label>
      {on && note && (
        <p className="m-preferences-note m-preferences-under" role={push.state === "failed" ? "alert" : asked ? "status" : undefined}>{t(note)}</p>
      )}
    </>
  );
}

export function NotifyPreferences({ t, language, keywords }: { t: Words; language: string; keywords: ReactNode }) {
  const level = useMyPref("notify_default");
  const override = useMyPref("mobile_override") === "true";
  const clock = (value: string) => new Intl.DateTimeFormat(language, clockShape()).format(new Date(`2000-01-01T${value}`));
  const reminder = useMyPref("reminder_time") || "09:00";
  const sound = useMyPref("huddle_sound");
  const levels = [
    { value: "", label: t("notifyEverything") },
    { value: "mentions", label: t("notifyMentionsDms"), about: "@you, @channel, @here" },
    // One who chose nothing before reads it as it is.
    ...(level === "nothing" ? [{ value: "nothing", label: t("notifyNothing") }] : []),
  ];
  const waitWord = (one: string) => one === "now" ? t("phoneWaitNow") : one === "" ? t("phoneWaitAway") : one === "1" ? t("phoneWaitMinute") : t("phoneWaitMinutes", { count: Number(one) });
  return (
    <section className="m-pref-small">
      <h3 className="m-pref-title">{t("notifyMessagingDefaults")}</h3>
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
      {/* As Slack's: a time typed or picked, a clock before it. */}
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
      <h3 className="m-pref-title">{t("soundAppearance")}</h3>
      <PrefTick name="notify_preview" byDefault words={<>{t("notifyPreviewTick")} <span className="m-dim">{t("notifyPreviewHint")}</span></>} />
      <PrefTick name="mute_messages" byDefault={false} words={t("muteMessages")} />
      <PrefTick name="mute_huddles" byDefault={false} words={t("muteHuddles")} />
      <p className="m-pref-label">{t("huddleSoundLabel")}</p>
      <div className="m-preferences-pick m-pref-sound">
        <SelectField label={t("huddleSoundLabel")} value={sound} options={HUDDLE_SOUNDS.map(([value, word]) => ({ value, label: t(word) }))}
          onChange={(next) => {
            void setMyPref("huddle_sound", next);
            // Picked, it is heard once.
            playHuddleSound(next);
          }} />
      </div>
    </section>
  );
}

/** "내 모바일 기기로 알림 전송:", the devices in bold as Slack has them. */
function sendTo(t: Words) {
  const [before, after = ""] = t("inactiveSendTo", { device: "\u0000" }).split("\u0000");
  return <>{before}<strong>{t("inactiveDevices")}</strong>{after}</>;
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
