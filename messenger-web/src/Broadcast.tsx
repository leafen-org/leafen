// A reply also sent to its conversation. In the conversation it stands under
// its sender's name with a line naming the thread it answers: the start of the
// thread's first message, pressed, the thread — or, the first message not at
// hand (or not words, or of a person the reader hid), "replied to a thread"
// with the thread a link. In the thread, a line over it — a #+ mark where its
// sender's picture stands — goes to where it stands in the conversation.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import * as I from "./icons";
import { useCovered } from "./hidePeople";
import { broadcast } from "./liveBus";
import "./broadcast.css";
import type { ShownMessage } from "./Message";
import { MrkdwnText } from "./MessageText";
import type { Words } from "./words";

/** The line over a reply also sent to the conversation, in the conversation. */
export function RepliedTo(props: { t: Words; root?: ShownMessage; names: Record<string, string>; me: string; onOpen?: () => void }) {
  const { t, root, onOpen } = props;
  const covered = useCovered(props.me);
  const words = root && root.subtype !== "tombstone" && !root.hidden && !covered(root.user) ? root.text.trim() : "";
  if (!words) {
    return (
      <div className="m-broadcast">
        {sentencePlaces({ link: <button type="button" className="m-broadcast-link" onClick={onOpen}>{t("repliedToShortLink")}</button> }, (at) => t("repliedToShort", at))}
      </div>
    );
  }
  return (
    <div className="m-broadcast m-broadcast-cut">
      <span className="m-broadcast-meta">{t("repliedTo")}</span>{" "}
      <button type="button" className="m-broadcast-link" onClick={onOpen}>
        <MrkdwnText text={words.split("\n")[0] ?? ""} names={props.names} me={props.me} cut />
      </button>
    </div>
  );
}

/** The line over a reply also sent, in its thread: where it stands in the
 * conversation (a channel, a group, a person). */
export function AlsoSent(props: { t: Words; channel: string; ts: string; kind: "channel" | "dm" | "group" }) {
  const { t } = props;
  const words = t(props.kind === "dm" ? "alsoSentDm" : props.kind === "group" ? "alsoSentGroup" : "alsoSentChannel");
  return (
    <div className="m-broadcast m-also-sent">
      <span className="m-also-mark" aria-hidden="true"><I.Hash size={12} /><I.Plus size={8} /></span>
      <button type="button" className="m-also-link" onClick={() => broadcast({ type: "open_message", channel: props.channel, ts: props.ts })}>{words}</button>
    </div>
  );
}
