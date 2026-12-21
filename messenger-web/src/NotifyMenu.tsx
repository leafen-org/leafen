// The conversation header's bell ("알림 편집"), as Slack's: hearing of
// every new post, mentions alone, or muting and hiding it (left at its
// default, it shows the reader's default); "추가 옵션" mutes it for a while
// (until tomorrow, an hour) and opens the default preferences. Its advanced
// settings (desktop, mobile, a badge for every message, following every
// thread) come with notifications' delivery. A sidebar row's own menu has
// the same lines (NotifyLines, NotifyMore).
import { useRef, useState, type ReactNode } from "react";

import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { mutedNow, type NotifyPref } from "./useNotifyPrefs";
import type { Words } from "./words";
import { Submenu, SubmenuRow } from "./Submenu";

/** When "내일까지" ends: tomorrow at nine in the morning (a guess at Slack's). */
function tomorrowMorning(now = new Date()): number {
  return Math.floor(new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 9).getTime() / 1000);
}

type OnSet = (name: "desktop" | "muted", value: string, until?: number) => void;

/** Which of the three a conversation is heard of by: muted, mentions, or every post. */
export function notifyChosen(pref: NotifyPref | undefined, global?: string): "muted" | "mention" | "everything" {
  const desktop = !pref?.desktop || pref.desktop === "default" ? global : pref.desktop;
  return mutedNow(pref) ? "muted" : desktop === "mention" || desktop === "mentions_dms" ? "mention" : "everything";
}

/** "다음에 대해 알림..." and its three choices — in a sidebar row's menu
 * (plain), without the words under each. */
export function NotifyLines({ t, chosen, onSet, close, plain }: { t: Words; chosen: string; onSet: OnSet; close: () => void; plain?: boolean }) {
  const choice = (value: string, label: string, hint: string, run: () => void) => (
    <button type="button" role="menuitemradio" aria-checked={chosen === value} className="m-notify-choice" onClick={() => (close(), run())}>
      <span className="m-menu-check">{chosen === value && <I.Check size={14} />}</span>
      {value === "muted" ? <I.BellOff size={16} /> : <I.Bell size={16} />}
      <span className="m-menu-words">
        {label}
        {!plain && <small>{hint}</small>}
      </span>
    </button>
  );
  return (
    <>
      <div className="m-menu-group">{t("notifyAbout")}</div>
      {choice("everything", t("notifyAllPosts"), t("notifyAllPostsHint"), () => onSet("desktop", "everything"))}
      {choice("mention", t("notifyMentions"), t("notifyMentionsHint"), () => onSet("desktop", "mention"))}
      {choice("muted", t("notifyMute"), t("notifyMuteHint"), () => onSet("muted", "true"))}
    </>
  );
}

/** "추가 옵션 ›": muting for a while, and the default preferences. */
export function NotifyMore(props: { t: Words; open: boolean; onOpen: () => void; onClose: () => void; onSet: OnSet; close: () => void; className?: string }) {
  const { t, close, onSet } = props;
  const item = (word: ReactNode, run: () => void) => <button type="button" role="menuitem" onClick={() => (close(), run())}>{word}</button>;
  return (
    <SubmenuRow open={props.open} onOpen={props.onOpen} onClose={props.onClose} row={<><span>{t("moreOptions")}</span><I.CaretRight size={12} /></>}>
      <Submenu className={props.className ?? "m-notify-more"}>
        <div className="m-menu-group">{t("muteForAWhile")}</div>
        {item(t("untilTomorrow"), () => onSet("muted", "true", tomorrowMorning()))}
        {item(t("forOneHour"), () => onSet("muted", "true", Math.floor(Date.now() / 1000) + 3600))}
        <div className="m-menu-line" role="separator" />
        {item(t("editDefaultPreferences"), () => broadcast({ type: "open_preferences", section: "notifications" }))}
      </Submenu>
    </SubmenuRow>
  );
}

export function NotifyMenu(props: {
  t: Words;
  pref?: NotifyPref;
  global?: string;
  onSet: OnSet;
  // A bordered button saying the choice (a details window's), not the bell alone.
  pill?: boolean;
}) {
  const { t, pref } = props;
  const [open, setOpen] = useState<{ top: number; right: number } | null>(null);
  const [more, setMore] = useState(false);
  const bell = useRef<HTMLButtonElement>(null);
  useLive((event) => void (event.type === "open_notify" && !props.pill && bell.current?.click()));
  const muted = mutedNow(pref);
  const chosen = notifyChosen(pref, props.global);
  const close = () => {
    setOpen(null);
    setMore(false);
  };
  return (
    <span className="m-menu-holder">
      <button
        ref={bell}
        type="button"
        className={props.pill ? "m-details-pill" : "m-icon-button"}
        aria-label={t("editNotifications")}
        title={t("editNotifications")}
        aria-expanded={Boolean(open)}
        onClick={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          if (open) close();
          else if (props.pill) setOpen({ top: box.bottom + 4, right: Math.max(8, window.innerWidth - box.left - 300) });
          else setOpen({ top: box.bottom + 4, right: Math.max(8, window.innerWidth - box.right) });
        }}
      >
        {muted ? <I.BellOff size={props.pill ? 14 : 18} /> : <I.Bell size={props.pill ? 14 : 18} />}
        {props.pill && (
          <>
            <span>{chosen === "muted" ? t("muted") : chosen === "mention" ? t("notifyMentions") : t("notifyAllPosts")}</span>
            <I.Caret size={10} />
          </>
        )}
      </button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={close} />
          <div className="m-menu m-notify-menu" role="menu" style={{ position: "fixed", top: open.top, right: open.right, left: "auto" }}>
            <NotifyLines t={t} chosen={chosen} onSet={props.onSet} close={close} />
            <div className="m-menu-line" role="separator" />
            <NotifyMore t={t} open={more} onOpen={() => setMore(true)} onClose={() => setMore(false)} onSet={props.onSet} close={close} />
          </div>
        </>
      )}
    </span>
  );
}
