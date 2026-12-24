// The conversation header's bell ("알림 편집"): hearing of every new post,
// mentions alone, or muting and hiding it (left at its default, it shows the
// reader's default); "추가 옵션" mutes it for a while (until tomorrow, an hour),
// opens the default preferences, and sets for this one apart from them
// (NotifyApart.tsx). A sidebar row's own menu has the same lines (NotifyLines,
// NotifyMore).
import { useRef, useState, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import type { Conversation } from "./Frame";
import { levelHere, mutedNow, type NotifyLevel, type NotifyPref } from "./useNotifyPrefs";
import type { Words } from "./words";
import { Submenu, SubmenuRow } from "./Submenu";

/** When "내일까지" ends: tomorrow at nine in the morning. */
function tomorrowMorning(now = new Date()): number {
  return Math.floor(new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 9).getTime() / 1000);
}

type OnSet = (name: "desktop" | "muted", value: string, until?: number) => void;

/** Which of the three a conversation is heard of by — muted, mentions, or every post —, or "nothing", none of them. */
export const notifyChosen = (pref: NotifyPref | undefined, global?: string): "muted" | NotifyLevel => (mutedNow(pref) ? "muted" : levelHere(pref, global));

/** Which it is, as a button that opens the choice says it. */
export const notifyWord = (t: Words, chosen: string): string => t(chosen === "muted" ? "muted" : chosen === "mention" ? "notifyMentions" : chosen === "nothing" ? "notifyNothing" : "notifyAllPosts");

/** "다음에 대해 알림..." and its three choices — in a conversation's own menu
 * (plain), which names the part itself, without that head or the words under each. */
export function NotifyLines({ t, chosen, onSet, close, plain }: { t: Words; chosen: string; onSet: OnSet; close: () => void; plain?: boolean }) {
  // With the words under each (the header's): the mark beside both lines'
  // middle, the words running on to a second line, the chosen one in the link's
  // color, its tick hung before the mark.
  const choice = (value: string, label: string, hint: string, run: () => void) => (
    <button type="button" role="menuitemradio" aria-checked={chosen === value} className={plain ? "m-notify-choice" : "m-notify-choice m-notify-rich"}
      onClick={() => (close(), run())}>
      <span className="m-menu-check">{chosen === value && <I.Check size={plain ? 14 : 16} />}</span>
      <span className="m-notify-mark">{value === "muted" ? <I.BellOff size={plain ? 16 : 20} /> : <I.Bell size={plain ? 16 : 20} />}</span>
      <span className="m-menu-words">
        {label}
        {!plain && <small>{hint}</small>}
      </span>
    </button>
  );
  return (
    <>
      {!plain && <div className="m-menu-group">{t("notifyAbout")}</div>}
      {choice("everything", t("notifyAllPosts"), t("notifyAllPostsHint"), () => onSet("desktop", "everything"))}
      {choice("mention", t("notifyMentions"), t("notifyMentionsHint"), () => onSet("desktop", "mention"))}
      {choice("muted", t("notifyMute"), t("notifyMuteHint"), () => onSet("muted", "true"))}
    </>
  );
}

/** "추가 옵션 ›": muting for a while, the default preferences, and what is set for this conversation apart from them
 * (of: which it is, nothing for one that isn't there yet). */
export function NotifyMore(props: { t: Words; of?: Conversation; open: boolean; onOpen: () => void; onClose: () => void; onSet: OnSet; close: () => void; className?: string }) {
  const { t, of, close, onSet } = props;
  const item = (word: ReactNode, run: () => void) => <button type="button" role="menuitem" onClick={() => (close(), run())}>{word}</button>;
  return (
    <SubmenuRow open={props.open} onOpen={props.onOpen} onClose={props.onClose} row={<><span>{t("moreOptions")}</span><I.CaretRight size={12} /></>}>
      <Submenu className={props.className ?? "m-notify-more"}>
        <div className="m-menu-group">{t("muteForAWhile")}</div>
        {item(t("untilTomorrow"), () => onSet("muted", "true", tomorrowMorning()))}
        {item(t("forOneHour"), () => onSet("muted", "true", Math.floor(Date.now() / 1000) + 3600))}
        <div className="m-menu-line" role="separator" />
        {item(t("editDefaultPreferences"), () => broadcast({ type: "open_preferences", section: "notifications" }))}
        {of && (
          <button type="button" role="menuitem" onClick={(event) => {
            // The keys go back to the button this menu is of as the window closes.
            event.currentTarget.closest(".m-menu-holder")?.querySelector("button")?.focus();
            close();
            broadcast({ type: "open_notify_apart", conversation: of });
          }}>{t("notifyApart")}</button>
        )}
      </Submenu>
    </SubmenuRow>
  );
}

export function NotifyMenu(props: {
  t: Words;
  of: Conversation;
  pref?: NotifyPref;
  global?: string;
  onSet: OnSet;
  // A bordered button saying the choice (a details window's), not the bell alone.
  pill?: boolean;
}) {
  const { t, pref } = props;
  const [open, setOpen] = useState<{ top: number; end: number } | null>(null);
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
          else if (props.pill) setOpen({ top: box.bottom + 4, end: Math.max(8, window.innerWidth - sidesOf(box).start - 300) });
          else setOpen({ top: box.bottom + 4, end: Math.max(8, window.innerWidth - sidesOf(box).end) });
        }}
      >
        {muted ? <I.BellOff size={props.pill ? 14 : 18} /> : <I.Bell size={props.pill ? 14 : 18} />}
        {props.pill && (
          <>
            <span>{notifyWord(t, chosen)}</span>
            <I.Caret size={10} />
          </>
        )}
      </button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={close} />
          <div className="m-menu m-notify-menu" role="menu" style={{ position: "fixed", top: open.top, insetInlineEnd: open.end, insetInlineStart: "auto" }}>
            <NotifyLines t={t} chosen={chosen} onSet={props.onSet} close={close} />
            <div className="m-menu-line" role="separator" />
            <NotifyMore t={t} of={props.of.id.startsWith("U") ? undefined : props.of} open={more} onOpen={() => setMore(true)} onClose={() => setMore(false)} onSet={props.onSet} close={close} />
          </div>
        </>
      )}
    </span>
  );
}
