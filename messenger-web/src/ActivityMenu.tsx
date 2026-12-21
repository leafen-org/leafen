// What can be done with one item of the activity, as its ⋮ and a right-click
// on it list it in Slack: read or not, a to-do, a reminder on it, its channel muted or not, its link,
// clearing it and those before it, and opening it at home or beside.
import { useState } from "react";

import type { FeedItem, RowActions } from "./ActivityRow";
import * as I from "./icons";
import { reminderChoices } from "./schedule";
import { useSplitOffered } from "./splitView";
import { Submenu, SubmenuRow } from "./Submenu";
import { AtPointer } from "./Under";
import { mutedHere } from "./useNotifyPrefs";
import type { Words } from "./words";

const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

export function ActivityMenu(props: { t: Words; language: string; feed: FeedItem; at: { x: number; y: number }; actions: RowActions; onClose: () => void }) {
  const { t, feed, actions, onClose } = props;
  const { item } = feed;
  const [reminding, setReminding] = useState(false);
  const offered = useSplitOffered();
  const reminder = item.type === "reminder";
  const line = <div className="m-menu-line" role="separator" />;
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
        {row(t(feed.is_unread ? "markRead" : "markUnread"), () => actions.mark([feed.key], feed.is_unread ? "read" : "unread"), feed.is_unread ? I.Check : I.Unreads, "U")}
        {item.message && !reminder && row(t("addTodo"), () => actions.addTodo(feed), I.CheckCircle, "A")}
        {line}
        {item.message && !reminder && (
          <SubmenuRow open={reminding} onOpen={() => setReminding(true)} onClose={() => setReminding(false)} row={<><span>{t("activityRemind")}</span><I.CaretRight size={14} /></>}>
            <Submenu>
              {reminderChoices(t, props.language).map(([label, due]) => <button key={label} type="button" role="menuitem" onClick={() => (onClose(), actions.remind(feed, due))}><span>{label}</span></button>)}
              <button type="button" role="menuitem" onClick={() => (onClose(), actions.remind(feed))}><span>{t("customEllipsis")}</span></button>
            </Submenu>
          </SubmenuRow>
        )}
        {(item.channel_type === "channel" || item.channel_type === "group") && row(t(mutedHere(item.channel ?? "") ? "unmuteChannel" : "muteChannel"), () => actions.mute(feed))}
        {item.message && row(t("copyLink"), () => actions.copyLink(feed))}
        {!feed.is_cleared && line}
        {!feed.is_cleared && row(t("clearThrough"), () => actions.clearThrough(feed), I.Eraser)}
        {led && line}
        {led && row(t("openInHome"), () => actions.openAtHome(feed), I.Home)}
        {led && offered && row(t("openInSplit"), () => actions.open(feed), undefined, `${MAC ? "⌘ Opt" : "Ctrl Alt"} ${t("clickWord")}`)}
    </AtPointer>
  );
}
