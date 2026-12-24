// The line under a message that has a thread, or that the reader has replies
// waiting in: who replied and how many replies there are, how many the reader
// scheduled there and whether they left one unsent, and whether some wait to be
// read; before anyone replied, when the first of theirs goes.
import { HiddenFace, useCovered } from "./hidePeople";
import * as I from "./icons";
import type { MessageActions, ShownMessage } from "./Message";
import { whenLabel } from "./schedule";
import { Avatar } from "./ui";
import type { Words } from "./words";
import "./threadLink.css";

export function ThreadLink(props: { t: Words; language: string; message: ShownMessage; actions: MessageActions; names: Record<string, string> }) {
  const { t, language, message, actions, names } = props;
  const covered = useCovered(actions.me);
  const count = message.replyCount ?? 0, waits = actions.threadScheduledAt?.(message.ts);
  if (!actions.onThread || (count === 0 && !waits)) return null;
  const drafted = actions.threadDraftAt?.(message.ts);
  const scheduled = waits ? t("repliesScheduled", { count: waits.count }) : "";
  const said = count === 0 ? scheduled
    : !waits ? t(drafted ? "repliesWithDraft" : "replies", { count })
    : new Intl.ListFormat(language, { type: "unit", style: "short" }).format([t("replies", { count }), scheduled, ...(drafted ? [t("replyDraft")] : [])]);
  return (
    <button type="button" className="m-thread-link" onClick={() => actions.onThread?.(message.ts)}>
      {/* One the reader hid among them stands as one hidden. */}
      {count > 0 ? (message.replyUsers ?? []).slice(0, 5).map((user) => (covered(user) ? <HiddenFace key={user} size={24} />
        : <Avatar key={user} name={names[user] ?? user} size={24} id={user} />)) : <I.Clock size={16} />}
      <span className="m-thread-count">{said}</span>
      {message.threadUnread && <span className="m-thread-unread">{t("threadUnread")}</span>}
      {count === 0 && waits && <span className="m-thread-when">{whenLabel(t, language, waits.at)}</span>}
    </button>
  );
}
