// The rail's own picture and its menu: who the reader is, "알림" — paused until
// when (with "알림 재개"), or pausing them for 30 minutes to next week or until
// a time of one's own, and editing working hours — their status, being away,
// their profile, the preferences and the account page, and signing out of
// Leafen — the account on this browser, every service's, as the line says. The
// picture shows the status's emoji over it and whether they are active.
import { useContext, useState } from "react";

import { ACCOUNT_PAGE_PATH } from "@leafen/shared-web/commonSignIn";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { act } from "./act";
import { CustomPause, minutesUntil } from "./CustomPause";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { Preferences, type PreferencesSection } from "./Preferences";
import { Avatar } from "./ui";
import { Face, PresenceDot, statusWords } from "./Presence";
import { usePresence } from "./usePresence";
import { useMyDnd } from "./useDnd";
import { PeopleContext, statusOf } from "./usePeople";
import { clearStatus } from "./myStatus";
import { setPresence } from "./useProfile";
import type { Words } from "./words";
import { MenuParts } from "./MenuParts";
import { Submenu, SubmenuRow } from "./Submenu";
import { clockShape } from "./myPrefs";
import { AwayAsk } from "./AwayAsk";
import { useSignOut } from "./useSignOut";

function tomorrowAtNine(now = new Date()): Date {
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 9);
}
/** A time as it is said: its clock today, "내일" and its clock, else its weekday and clock. */
function whenWords(t: Words, language: string, at: Date): string {
  const clock = new Intl.DateTimeFormat(language, clockShape()).format(at);
  const today = new Date();
  const tomorrow = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 1);
  if (at.toDateString() === today.toDateString()) return clock;
  if (at.toDateString() === tomorrow.toDateString()) return t("pausedTomorrowAt", { time: clock });
  return t("dayAt", { day: new Intl.DateTimeFormat(language, { weekday: "long" }).format(at), time: clock });
}
function nextWeekAtNine(now = new Date()): Date {
  const days = ((8 - now.getDay()) % 7) || 7;
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() + days, 9);
}

export function ProfileMenu(props: { t: Words; language: string; me: { id: string; name: string }; size?: number }) {
  const { t } = props;
  const dnd = useMyDnd(props.me.id);
  const presence = usePresence(props.me.id);
  const user = useContext(PeopleContext).users[props.me.id];
  const status = user ? statusOf(user) : null;
  const name = user?.profile?.display_name || user?.profile?.real_name || props.me.name;
  const [open, setOpen] = useState(false);
  const [sub, setSub] = useState(false);
  const [custom, setCustom] = useState(false);
  const [preferences, setPreferences] = useState<PreferencesSection | null>(null);
  // Opened without a part named: on a phone, the list of parts first.
  const [listFirst, setListFirst] = useState(false);
  const openPreferences = (section?: PreferencesSection) => {
    setListFirst(!section);
    // Opened without a part named: its first, availability.
    setPreferences(section ?? "availability");
  };
  useLive((event) => {
    if (event.type === "open_preferences") openPreferences(event.section as PreferencesSection | undefined);
    if (event.type === "pause_notifications") setCustom(true);
  });
  // Signing out: what is written goes to the server first; what can't asks,
  // and goes from this device too once let go.
  const leaving = useSignOut(t);
  const signOut = () => {
    close();
    leaving.signOut();
  };
  const close = () => {
    setOpen(false);
    setSub(false);
  };
  const snooze = (minutes: number) => {
    close();
    void act("dnd.setSnooze", { num_minutes: String(minutes) }).then(() => void dnd.load());
  };
  const until = dnd.until ? new Date(dnd.until * 1000) : null;
  const untilWords = until ? whenWords(t, props.language, until) : "";
  return (
    <span className="m-menu-holder m-profile">
      <button type="button" className="m-profile-button" aria-label={name} aria-expanded={open} onClick={() => (open ? close() : setOpen(true))}>
        {status && <span className="m-profile-status" aria-hidden="true"><EmojiFace name={status.emoji} /></span>}
        <Face t={t} name={name} id={props.me.id} size={props.size ?? 36} />
      </button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={close} />
          <div className="m-menu m-profile-menu" role="menu">
            <div className="m-profile-head">
              <Avatar name={name} size={36} id={props.me.id} />
              <span>
                <strong>{name}</strong>
                <small><PresenceDot presence={presence} size={14} label="" /> {t(presence.active ? "available" : "presenceAway")}</small>
              </span>
            </div>
            <MenuParts t={t} menu="me" rows={{
              status: (
                <div className="m-profile-update">
                  <button type="button" role="menuitem" onClick={() => (close(), broadcast({ type: "open_status" }))}>
                    <span className="m-status-emoji">{status ? <EmojiFace name={status.emoji} /> : <I.Smile size={18} />}</span>
                    <span>{status ? statusWords(t, status.text, status.canonical) : t("updateStatus")}</span>
                  </button>
                  {status && (
                    <button type="button" className="m-icon-button m-status-clear" aria-label={t("clearStatus")} onClick={() => void clearStatus(user)}><I.Close size={12} /></button>
                  )}
                </div>
              ),
              away: (
                <button type="button" role="menuitem" onClick={() => (close(), void setPresence(presence.active))}>
                  <span>{sentencePlaces({ state: <strong>{t(presence.active ? "awayWord" : "activeWord")}</strong> },
                    (at) => t(presence.active ? "setYourselfAway" : "setYourselfActive", at))}</span>
                </button>
              ),
              profile: <button type="button" role="menuitem" onClick={() => (close(), broadcast({ type: "open_profile", user: props.me.id }))}>{t("profile")}</button>,
              pause: (
                <SubmenuRow open={sub} onOpen={() => setSub(true)} onClose={() => setSub(false)}
                  row={<><span>{t("notifications")}</span><span className="m-menu-value">{t(dnd.paused ? "paused" : "on")}</span><I.CaretRight size={12} /></>}>
                    <Submenu className="m-profile-sub">
                      {dnd.paused ? (
                        <button type="button" role="menuitem" className="m-profile-resume" onClick={() => (close(), void act("dnd.endDnd").then(() => void dnd.load()))}>
                          <span>{t("resumeNotifications")}</span>
                          {untilWords && <small>{t("pausedUntil", { when: untilWords })}</small>}
                        </button>
                      ) : (
                        <>
                          <div className="m-menu-group">{t("pauseFor")}</div>
                          <button type="button" role="menuitem" onClick={() => snooze(30)}>{t("minutes30")}</button>
                          <button type="button" role="menuitem" onClick={() => snooze(60)}>{t("forOneHour")}</button>
                          <button type="button" role="menuitem" onClick={() => snooze(120)}>{t("hours2")}</button>
                          <button type="button" role="menuitem" onClick={() => snooze(minutesUntil(tomorrowAtNine()))}>{t("untilTomorrow")}</button>
                          <button type="button" role="menuitem" onClick={() => snooze(minutesUntil(nextWeekAtNine()))}>{t("untilNextWeek")}</button>
                          <button type="button" role="menuitem" onClick={() => (close(), setCustom(true))}>{t("customPause")}</button>
                          <div className="m-menu-line" role="separator" />
                          <button type="button" role="menuitem" onClick={() => (close(), openPreferences("availability"))}>{t("editWorkingHours")}</button>
                        </>
                      )}
                      <div className="m-menu-line" role="separator" />
                      <p className="m-menu-note">{t("vipNote")}</p>
                    </Submenu>
                </SubmenuRow>
              ),
              preferences: <button type="button" role="menuitem" onClick={() => (close(), openPreferences())}>{t("preferences")}</button>,
              account: (
                <button type="button" role="menuitem" onClick={() => (close(), openOwnPlace(ACCOUNT_PAGE_PATH))}>
                  <span>{t("accountSettings")}</span>
                  <I.OpenInNew size={16} />
                </button>
              ),
              "sign-out": <button type="button" role="menuitem" onClick={signOut}>{t("signOutOfLeafen")}</button>,
            }} />
          </div>
        </>
      )}
      {leaving.asking}
      {custom && <CustomPause t={t} language={props.language} onClose={() => setCustom(false)} onPause={(minutes) => (setCustom(false), snooze(minutes))} />}
      <AwayAsk t={t} me={props.me.id} />
      {preferences && (
        <Preferences t={t} language={props.language} me={props.me.id} section={preferences} listFirst={listFirst} onSection={setPreferences}
          onClose={() => setPreferences(null)} />
      )}
    </span>
  );
}
