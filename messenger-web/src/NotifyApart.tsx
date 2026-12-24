// What of one conversation's notifications is set apart from the reader's
// own settings (환경설정 › 알림), opened from a notifications menu's "추가
// 옵션": whether their computers and their phones hear of it, what their
// phones hear of when that isn't what their computers do, whether every
// thread in it is followed, and — where every new post is heard of — whether
// its badge counts them all, or — where mentions alone are — whether @channel
// and @here count as those. A muted one has its devices alone. Each goes as
// it is pressed. A device pressed back to what the reader's own settings say
// follows those again.
import { useId, useState, type ReactNode } from "react";

import { AT, ChannelWordsOf } from "./channelMark";
import { Over } from "./Confirm";
import type { HeadSource } from "./DetailsHead";
import type { Conversation } from "./Frame";
import { useNamed } from "./hidePeople";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { useMyPref } from "./myPrefs";
import { useDesktopNotices } from "./NotifyPreferences";
import { levelHere, levelOf, mutedNow } from "./useNotifyPrefs";
import type { Words } from "./words";

/** The window, over the screens while a menu's line asked for it. */
export function NotifyApart(props: { t: Words; language: string; notify: HeadSource["notify"] }) {
  const [of, setOf] = useState<Conversation | null>(null);
  useLive((event) => void (event.type === "open_notify_apart" && setOf(event.conversation as Conversation)));
  return of && props.notify ? <ApartWindow {...props} notify={props.notify} of={of} onClose={() => setOf(null)} /> : null;
}

const LEVELS = [["everything", "notifyAllPosts", "notifyAllPostsHint"], ["mention", "notifyMentions", "notifyMentionsHint"]] as const;
const LEVEL_WORDS = { everything: "notifyAllPosts", mention: "notifyMentions", nothing: "notifyNothing" } as const;

function ApartWindow({ t, language, notify, of, onClose }: { t: Words; language: string; notify: NonNullable<HeadSource["notify"]>; of: Conversation; onClose: () => void }) {
  const pref = notify.prefs[of.id];
  const mine = { desktop_push: useMyPref("notify_desktop") !== "false", mobile_push: useMyPref("notify_mobile") !== "false" };
  const phonesApart = useMyPref("mobile_override") === "true";
  const phonesLevel = levelOf(useMyPref("notify_mobile_level"));
  const named = useNamed(t, language);
  const computers = pref?.desktop_push ?? mine.desktop_push;
  const phones = pref?.mobile_push ?? mine.mobile_push;
  const notices = useDesktopNotices(computers);
  const level = levelHere(pref, notify.global);
  const muted = mutedNow(pref);
  const channel = of.kind === "channel" && !muted;
  const leftDefault = !pref?.desktop || pref.desktop === "default";
  const onPhones = pref?.mobile === "same" ? level : (pref?.mobile ?? (leftDefault && phonesApart ? phonesLevel : level));
  const [choosing, setChoosing] = useState(onPhones !== level);
  const group = useId();
  const push = (name: "desktop_push" | "mobile_push", on: boolean) => void notify.set(of.id, name, on === mine[name] ? "default" : String(on));
  const row = (words: string, hint: string, on: boolean, set: (on: boolean) => void, more?: ReactNode) => (
    <div className="m-apart-row">
      <label className="m-big-switch">
        <span>
          <strong>{words}</strong>
          <small>{hint}</small>
        </span>
        <input type="checkbox" role="switch" checked={on} onChange={(event) => set(event.target.checked)} />
      </label>
      {more}
    </div>
  );
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-apart" role="dialog" aria-label={t("notifyApartTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>
            {t("notifyApartTitle")}
            <small>
              {of.kind === "channel" ? <ChannelWordsOf id={of.id} said={`#${AT}`} name={named.conversation(of)} /> : named.conversation(of)} · {t(muted ? "muted" : LEVEL_WORDS[level])}
            </small>
          </h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={20} /></button>
        </div>
        {!muted && level === "everything" && !computers && !phones && <p className="m-apart-warning" role="status"><I.Warning size={16} />{t("notifyApartNowhere")}</p>}
        {row(t("notifyDesktopTick"), t("notifyApartDesktopHint"), computers, (on) => {
          push("desktop_push", on);
          if (on) notices.ask();
        }, notices.note && <p className="m-apart-note" role={notices.role}>{t(notices.note)}</p>)}
        {row(t("notifyMobileTick"), t("notifyApartMobileHint"), phones, (on) => push("mobile_push", on), channel && (
          <>
            <button type="button" className="m-link-button m-apart-other" aria-expanded={choosing && phones} disabled={!phones} onClick={() => setChoosing(!choosing)}>
              {t("notifyApartMobileOther")}
              <I.Caret size={12} />
            </button>
            {choosing && phones && (
              <div className="m-apart-levels" role="radiogroup" aria-labelledby={group}>
                <strong id={group}>{t("notifyMobileLevel")}</strong>
                {LEVELS.map(([value, word, hint]) => (
                  <label key={value}>
                    <input type="radio" name={group} checked={onPhones === value} onChange={() => void notify.set(of.id, "mobile", value === level ? "same" : value)} />
                    <span>
                      {t(word)}
                      <small>{t(value === level ? "notifyApartSame" : hint)}</small>
                    </span>
                  </label>
                ))}
              </div>
            )}
          </>
        ))}
        {!muted && <hr />}
        {channel && level === "everything" && row(t("notifyApartCount"), t("notifyApartCountHint"), Boolean(pref?.badge_all), (on) => void notify.set(of.id, "badge_all", String(on)))}
        {!muted && row(t("notifyApartThreads"), t("notifyApartThreadsHint"), Boolean(pref?.follow_threads), (on) => void notify.set(of.id, "follow_threads", String(on)))}
        {channel && level === "mention" && row(t("notifyApartBroadcasts"), t("notifyApartBroadcastsHint"), !pref?.no_broadcasts,
          (on) => void notify.set(of.id, "broadcasts", String(on)))}
      </div>
    </Over>
  );
}
