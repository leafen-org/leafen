// The list over the box as one types "@" or ":", as Slack's: people (and
// everyone) or emoji, the chosen one marked Enter, the keys below. As one
// types "/", each line on two: its name (and what it takes), then where it
// comes from — the messenger's own, or an app — and what it does.
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";

import type { Emoji } from "./emoji";
import type { Person } from "./Frame";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import type { Slash } from "./slash";
import { Avatar } from "./ui";
import type { Usergroup } from "./usergroups";
import type { Channel } from "./Frame";
import type { Words } from "./words";
import { otherName } from "./peopleNames";

export type Suggestion = { name: string; token: string; person?: Person; emoji?: Emoji; group?: Usergroup; slash?: Slash; channel?: Channel;
  // Not in the channel written to.
  outside?: boolean;
  // @here or @channel, and whether it is off where one writes.
  call?: { word: "here" | "channel"; off: boolean } };

function markOf({ name, emoji, person, group, slash, channel }: Suggestion) {
  if (channel?.archived) return <I.Archive size={16} />;
  if (channel) return channel.isPrivate ? <I.Lock size={16} /> : <I.Hash size={16} />;
  if (slash?.image) return <img className="m-avatar" src={slash.image} alt="" width={20} height={20} />;
  if (slash?.workflow) return <I.Workflow size={18} />;
  if (slash?.app) return <I.Apps size={18} />;
  if (slash) return <img className="m-suggest-own" src={serviceIconUrl("messenger", 20)} srcSet={serviceIconSrcSet("messenger", 20)} alt="" width={20} height={20} />;
  if (emoji) return <span className="m-suggest-emoji"><EmojiFace name={emoji.name} /></span>;
  if (person) return <Avatar name={name} size={20} id={person.id} />;
  return group ? <I.People size={18} /> : <I.At size={18} />;
}

// A "/" line's second line: where it comes from, and what it does.
function slashFrom(t: Words, slash: Slash) {
  const app = Boolean(slash.workflow || slash.app || slash.shortcut);
  const about = slash.about && slash.about !== slash.name ? slash.about : app ? slash.app : "";
  return (
    <span className="m-suggest-dim">
      <b>{t(app ? "slashFromApp" : "slashFromOwn")}</b>
      {about && ` · ${about}`}
    </span>
  );
}

export function SuggestList(props: { t: Words; suggestions: Suggestion[]; chosen: number; onPick: (suggestion: Suggestion) => void }) {
  const { t } = props;
  if (props.suggestions.some((one) => one.slash)) {
    return (
      <div className="m-suggest m-suggest-slash" role="listbox">
        {props.suggestions.map((suggestion, index) => (
          <button key={suggestion.token} type="button" role="option" aria-selected={index === props.chosen} className="m-suggest-row"
            ref={index === props.chosen ? (row) => row?.scrollIntoView({ block: "nearest" }) : undefined}
            onMouseDown={(event) => (event.preventDefault(), props.onPick(suggestion))}>
            {markOf(suggestion)}
            <span className="m-suggest-lines">
              <strong>{suggestion.name}{suggestion.slash?.takes && <span> {suggestion.slash.takes}</span>}</strong>
              {suggestion.slash && slashFrom(t, suggestion.slash)}
            </span>
            {index === props.chosen && <span className="m-suggest-enter">Enter</span>}
          </button>
        ))}
      </div>
    );
  }
  const channels = props.suggestions.every((one) => one.channel);
  return (
    <div className={channels ? "m-suggest m-suggest-channels" : "m-suggest"} role="listbox">
      {props.suggestions.map((suggestion, index) => (
        <button
          key={suggestion.token}
          type="button"
          role="option"
          aria-selected={index === props.chosen}
          aria-disabled={suggestion.call?.off || undefined}
          className={suggestion.call?.off ? "m-suggest-row m-suggest-off" : "m-suggest-row"}
          onMouseDown={(event) => {
            event.preventDefault();
            props.onPick(suggestion);
          }}
        >
          {markOf(suggestion)}
          {suggestion.channel?.archived ? <span className="m-suggest-dim">{t("archivedName", { channel: suggestion.name })}</span> : <strong>{suggestion.group?.name ?? suggestion.name}</strong>}
          {suggestion.group && <span className="m-suggest-dim">({t("memberCount", { count: suggestion.group.users?.length ?? 0 })})</span>}
          {suggestion.person && otherName(suggestion.person) && <span className="m-suggest-dim">{otherName(suggestion.person)}</span>}
          {suggestion.person?.me && <span className="m-suggest-dim">({t("you")})</span>}
          {suggestion.channel?.placeName && <span className="m-suggest-dim">{suggestion.channel.placeName}</span>}
          {suggestion.call && <span className="m-suggest-dim">{t(suggestion.call.word === "here" ? "callHereAbout" : "callChannelAbout")}</span>}
          {suggestion.outside && <span className="m-suggest-dim m-suggest-outside">{t("notInChannel")}</span>}
          {suggestion.call?.off && <span className="m-suggest-dim m-suggest-outside">{t("callOffHere")}</span>}
          {index === props.chosen && <span className="m-suggest-enter">Enter</span>}
        </button>
      ))}
      {!channels && <div className="m-suggest-foot">{t("suggestKeys")}</div>}
    </div>
  );
}
