// What can be done with one item of the activity, from its ⋮ and a right-click
// on it: read or not, its link, opening it at home or beside, a to-do of it or
// none, a reminder on it, its channel muted or not, clearing it and those before
// it; and a reminder's own for putting it off.
import { useState } from "react";

import type { FeedItem, RowActions } from "./ActivityRow";
import * as I from "./icons";
import { reminderChoices } from "./schedule";
import { MenuParts } from "./MenuParts";
import { useSplitOffered } from "./splitView";
import { Submenu, SubmenuRow } from "./Submenu";
import { AtPointer, Under } from "./Under";
import { mutedHere } from "./useNotifyPrefs";
import type { Words } from "./words";

const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

export function ActivityMenu(props: { t: Words; language: string; feed: FeedItem; at: { x: number; y: number }; actions: RowActions; onClose: () => void }) {
  const { t, feed, actions, onClose } = props;
  const { item } = feed;
  const [reminding, setReminding] = useState(false);
  const offered = useSplitOffered();
  const reminder = item.type === "reminder";
  const row = (label: string, run: () => void, mark?: typeof I.Plus, hint?: string) => {
    const Mark = mark;
    return (
      <button type="button" role="menuitem" onClick={() => (onClose(), run())}>
        {Mark && <Mark size={16} />}
        <span>{label}</span>
        {hint && <span className="m-menu-hint">{hint}</span>}
      </button>
    );
  };
  const led = Boolean(item.channel ?? item.todo?.channel_id);
  return (
    <AtPointer at={props.at} label={t("moreActions")} className="m-activity-menu" onClose={onClose}>
      <MenuParts t={t} menu="activity" rows={{
        mark: row(t(feed.is_unread ? "markRead" : "markUnread"), () => actions.mark([feed.key], feed.is_unread ? "read" : "unread"), feed.is_unread ? I.Check : I.Unreads, "U"),
        "copy-link": (item.message || item.todo?.message_ts) && row(t("copyLink"), () => actions.copyLink(feed)),
        home: led && row(t("openInHome"), () => actions.openAtHome(feed), I.Home),
        split: led && offered && row(t("openInSplit"), () => actions.open(feed), undefined, `${MAC ? "⌘ Opt" : "Ctrl Alt"} ${t("clickWord")}`),
        todo: (item.message || reminder) && row(t(actions.todo(feed) ? "removeTodo" : "addTodo"), () => actions.addTodo(feed), I.CheckCircle, "A"),
        remind: (item.message || reminder) && (
          <SubmenuRow open={reminding} onOpen={() => setReminding(true)} onClose={() => setReminding(false)} row={<><span>{t("activityRemind")}</span><I.CaretRight size={14} /></>}>
            <Submenu>
              {reminderChoices(t, props.language).map(([label, due]) => <button key={label} type="button" role="menuitem" onClick={() => (onClose(), actions.remind(feed, due))}><span>{label}</span></button>)}
              <button type="button" role="menuitem" onClick={() => (onClose(), actions.remind(feed))}><span>{t("customEllipsis")}</span></button>
            </Submenu>
          </SubmenuRow>
        ),
        mute: (item.channel_type === "channel" || item.channel_type === "group") && row(t(mutedHere(item.channel ?? "") ? "unmuteChannel" : "muteChannel"), () => actions.mute(feed)),
        clear: !feed.is_cleared && row(t("clearThrough"), () => actions.clearThrough(feed), I.Eraser),
      }} />
    </AtPointer>
  );
}

/** Putting a reminder off: for a while, till a time of one's own, or taken away. */
export function SnoozeMenu({ t, language, feed, actions, onClose }: { t: Words; language: string; feed: FeedItem; actions: RowActions; onClose: () => void }) {
  const row = (label: string, due?: Date | null) => <button key={label} type="button" role="menuitem" onClick={() => (onClose(), actions.remind(feed, due))}><span>{label}</span></button>;
  return (
    <Under label={t("reminderAgain")} role="menu" className="m-activity-snooze" onClose={onClose}>
      <div className="m-menu-group">{t("snooze")}</div>
      {reminderChoices(t, language, new Date(), true).map(([label, due]) => row(label, due))}
      {row(t("customEllipsis"))}
      <div className="m-menu-line" role="separator" />
      {row(t("clearReminder"), null)}
    </Under>
  );
}
