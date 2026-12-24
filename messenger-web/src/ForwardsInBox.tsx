// The messages a draft or a scheduled message forwards, small cards in its
// box: whose each is, where it was written and how it begins, as whoever writes
// reads it now — or that it can't be sent any more, till it is taken out. The
// messages linked to in a box stand the same (MessageLinksInBox.tsx). On
// the page of drafts and sent one is named by the same two.
import { AT, ChannelWordsOf } from "./channelMark";
import { HiddenFace, useCovered } from "./hidePeople";
import * as I from "./icons";
import type { SharedOriginal } from "./Message";
import { lineText } from "./mrkdwn";
import { Avatar } from "./ui";
import type { Words } from "./words";
import "./forwardsInBox.css";

export function ForwardsInBox(props: { t: Words; forwards: { key: string; card?: SharedOriginal }[]; onRemove: (key: string) => void; removes?: string; names?: Record<string, string> }) {
  const { t, removes = t("removeForward"), names = {} } = props;
  const covered = useCovered();
  return (
    <div className="m-forwards-waiting" role="list">
      {props.forwards.map(({ key, card }) => (
        <div key={key} role="listitem" className={card ? "m-forward-wait" : "m-forward-wait m-forward-gone"}>
          {card ? (
            <>
              <div className="m-forward-wait-head">
                {covered(card.author) ? <HiddenFace size={16} /> : <Avatar name={card.authorName} size={16} id={card.author} />}
                <strong>{covered(card.author) ? t("hiddenPerson") : card.authorName}</strong>
                <span><PlaceOf t={t} card={card} /></span>
              </div>
              <p>{covered(card.author) ? t("hiddenMessageTitle") : lineText(card.text, names)}</p>
            </>
          ) : (
            <p role="status">{t("forwardGone")}</p>
          )}
          <button type="button" className="m-attached-remove" aria-label={removes} title={removes} onClick={() => props.onRemove(key)}>
            <I.Close size={12} />
          </button>
        </div>
      ))}
    </div>
  );
}

// Where the message was written: its channel by name, or what the reader may know of it.
function PlaceOf({ t, card }: { t: Words; card: SharedOriginal }) {
  if (card.channelName) return <ChannelWordsOf id={card.channelID} said={`#${AT}`} name={card.channelName} known={card.private} size={13} />;
  return <>{t(card.channelName === undefined ? "directMessage" : "privateChannelMark")}</>;
}

/** A message forwarded with no words of its own, named in a list of what is yet to be sent. */
export function ForwardNamed({ t, card }: { t: Words; card?: SharedOriginal }) {
  const covered = useCovered();
  if (!card) return <span className="m-forward-named m-forward-gone"><I.Thread size={15} />{t("forwardGone")}</span>;
  const name = covered(card.author) ? t("hiddenPerson") : card.authorName;
  return <span className="m-forward-named"><I.Thread size={15} /><span>{name}</span><span><PlaceOf t={t} card={card} /></span></span>;
}
