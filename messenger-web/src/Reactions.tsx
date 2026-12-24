// The reactions under a message or a line of the messenger's own: one pill an
// emoji, the reader's own lit, and after them the button that adds another.
import { useContext } from "react";

import { emojiTitle, useEmojiNames } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import type { MessageActions, ShownMessage } from "./Message";
import { sentences, type Words } from "./words";
import { startsSaid } from "./workflow/reactionStarts";

export function Reactions({ t, message, actions, onMore }: { t: Words; message: ShownMessage; actions: Pick<MessageActions, "me" | "onReact">; onMore: (by: HTMLElement) => void }) {
  useEmojiNames();
  const channel = useContext(KitPlaceContext)?.channel;
  if (!message.reactions?.length) return null;
  return (
    <div className="m-reactions">
      {message.reactions.map((reaction) => {
        const mine = reaction.users.includes(actions.me);
        const starts = startsSaid(t, channel, reaction.name), name = t("reactionPill", { count: reaction.count, emoji: emojiTitle(reaction.name, true) });
        return (
          <button
            key={reaction.name}
            type="button"
            className={`m-reaction${mine ? " m-mine" : ""}`}
            aria-pressed={mine}
            aria-label={starts ? sentences(t, [name, starts]) : name}
            title={starts || undefined}
            onClick={() => actions.onReact(message.ts, reaction.name, !mine)}
          >
            <span><EmojiFace name={reaction.name} /></span>
            <span>{reaction.count}</span>
          </button>
        );
      })}
      <button type="button" className="m-reaction m-reaction-add" aria-label={t("addReaction")} title={t("addReaction")} onClick={(event) => onMore(event.currentTarget)}>
        <I.Smile size={16} />
      </button>
    </div>
  );
}
